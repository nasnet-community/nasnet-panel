package troubleshoot

import (
	"bufio"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	"nasnet-panel/pkg/routeros"
)

// apiServer speaks enough of the RouterOS API to log a client in and record what it changes.
type apiServer struct {
	mu      sync.Mutex
	changes []string
	scripts bool
}

func (s *apiServer) client(t *testing.T) *routeros.Client {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	client, err := routeros.NewClient(routeros.ConnectionConfig{
		Address: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "admin", Timeout: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func (s *apiServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	var words []string
	for {
		length, err := reader.ReadByte()
		if err != nil {
			return
		}
		if length > 0 {
			// Every word the fixes send is shorter than 16384 bytes.
			size := int(length)
			if length&0x80 != 0 {
				low, _ := reader.ReadByte()
				size = int(length&0x3f)<<8 | int(low)
			}
			word := make([]byte, size)
			if _, err := io.ReadFull(reader, word); err != nil {
				return
			}
			words = append(words, string(word))
			continue
		}

		var reply []string
		done := []string{"!done"}
		tag := ""
		words = slices.DeleteFunc(words, func(word string) bool {
			if strings.HasPrefix(word, ".tag=") {
				tag = word
				return true
			}
			return false
		})
		switch command := words[0]; {
		case command == "/login":
		case strings.HasSuffix(command, "/print"):
			if command == "/system/script/print" && s.scripts {
				reply = []string{"!re", "=.id=*S", "=name=" + domesticListScript}
			}
			if command == "/system/ntp/client/print" {
				reply = []string{"!re", "=enabled=true", "=servers=time.example"}
			}
		default:
			s.mu.Lock()
			s.changes = append(s.changes, strings.Join(words, " "))
			s.mu.Unlock()
			if strings.HasSuffix(command, "/add") {
				done = append(done, "=ret=*NEW")
			}
		}
		if len(reply) > 0 {
			writeSentence(conn, tag, reply)
		}
		writeSentence(conn, tag, done)
		words = nil
	}
}

func writeSentence(conn net.Conn, tag string, words []string) {
	if tag != "" {
		words = append(slices.Clone(words), tag)
	}
	var out []byte
	for _, word := range words {
		out = append(append(out, byte(len(word))), word...) //nolint:gosec // the replies are short
	}
	_, _ = conn.Write(append(out, 0))
}

func TestFixesChangeOnlyWhatTheFindingIsAbout(t *testing.T) {
	snap := func() *snapshot {
		return &snapshot{
			foreign:           &wanLink{name: LinkForeign, dhcpID: "*D1", oldRoutes: map[string]string{"*2": "100.99.0.1%ether1"}},
			domestic:          &wanLink{name: LinkDomestic, dhcpID: "*D2"},
			vpns:              []vpnClient{{name: "wg1", stale: []string{"*C"}}, {name: "wg2"}},
			disabledLeakDrops: []string{"*F1"},
			brokenLeakDrops:   []string{"*F2"},
			hasRefreshScript:  true,
		}
	}
	disabledRule := snap()
	disabledRule.vpnRuleID = "*R"

	for _, test := range []struct {
		name    string
		snap    *snapshot
		finding Finding
		want    []string
		started bool
	}{
		{"renew the Domestic address", snap(), Finding{Code: CodeWANNoAddress, Link: LinkDomestic}, []string{
			"/execute =script={/ip dhcp-client disable *D2\n:delay 1s\n/ip dhcp-client enable *D2}",
		}, false},
		{"use the current gateway", snap(), Finding{Code: CodeWANOldGateway, Link: LinkForeign}, []string{
			"/ip/route/set =.id=*2 =gateway=100.99.0.1%ether1",
		}, false},
		{"route the VPN servers", snap(), Finding{Code: CodeVPNNotRouted, Link: LinkVPN}, []string{
			"/system/script/run =number=VPNE-Refresh",
		}, false},
		{"close the stale connection", snap(), Finding{Code: CodeVPNStuck, Link: LinkVPN}, []string{
			"/ip/firewall/connection/remove =.id=*C",
		}, false},
		{"synchronize the clock", snap(), Finding{Code: CodeClockWrong}, []string{
			"/execute =script={/system ntp client set enabled=no\n/system ntp client set enabled=yes}",
		}, false},
		{"load the domestic list", snap(), Finding{Code: CodeDomesticListEmpty, Link: LinkDomestic}, []string{
			"/execute =script={/system script run DomesticIPUpdate}",
		}, true},
		{"add the VPN routing rule", snap(), Finding{Code: CodeLeakVPNRouting, Link: LinkVPN}, []string{
			"/routing/rule/add =action=lookup-only-in-table =table=to-VPN =routing-mark=to-VPN =comment=Routing the VPN Routing Mark",
		}, false},
		{"enable the VPN routing rule", disabledRule, Finding{Code: CodeLeakVPNRouting, Link: LinkVPN}, []string{
			"/routing/rule/enable =.id=*R",
		}, false},
		{"restore the VPN server guards", snap(), Finding{Code: CodeLeakVPNServer, Link: LinkVPN}, []string{
			"/ip/firewall/filter/remove =.id=*F2", "/ip/firewall/filter/enable =.id=*F1", "/system/script/run =number=VPNE-Refresh",
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &apiServer{scripts: true}
			started, err := applyFix(server.client(t), test.snap, &test.finding)
			if err != nil {
				t.Fatal(err)
			}
			server.mu.Lock()
			defer server.mu.Unlock()
			if !slices.Equal(server.changes, test.want) || started != test.started {
				t.Errorf("started %v, sent\n%s\nwant\n%s", started, strings.Join(server.changes, "\n"), strings.Join(test.want, "\n"))
			}
		})
	}
}

func TestDNSGuardFixAddsEveryResolver(t *testing.T) {
	server := &apiServer{}
	if _, err := applyFix(server.client(t), &snapshot{}, &Finding{Code: CodeLeakDNS, Link: LinkVPN}); err != nil {
		t.Fatal(err)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	for _, address := range []string{"9.9.9.9", "8.8.8.8", "8.8.4.4"} {
		if !slices.ContainsFunc(server.changes, func(change string) bool {
			return strings.HasPrefix(change, "/ip/route/add =dst-address="+address+"/32 =blackhole=yes")
		}) {
			t.Errorf("no guard was added for %s: %v", address, server.changes)
		}
	}
}

func TestProblemsTheUserHasToSolveHaveNoFix(t *testing.T) {
	client := (&apiServer{}).client(t)
	for _, code := range []string{CodeWANNoLink, CodeWANNoInternet, CodeVPNNoTraffic, CodeDNSNotAnswering, "unknown"} {
		if _, err := applyFix(client, &snapshot{}, &Finding{Code: code}); !errors.Is(err, ErrNoFix) {
			t.Errorf("%s: got %v", code, err)
		}
	}
}
