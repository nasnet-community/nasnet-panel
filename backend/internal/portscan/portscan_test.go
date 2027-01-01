package portscan

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"nasnet-panel/internal/db"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

const (
	filterMenu  = "/ip/firewall/filter"
	addressMenu = "/ip/firewall/address-list"
	listMenu    = "/interface/list"
	leaseMenu   = "/ip/dhcp-server/lease"
)

// fakeRouter answers the RouterOS API from tables in memory.
type fakeRouter struct {
	mu       sync.Mutex
	menus    map[string][]map[string]string
	nextID   int
	failAdd  string // comment of the rule the router refuses
	commands int
}

func newFakeRouter(t *testing.T) (*fakeRouter, *routeros.Client) {
	t.Helper()
	router := &fakeRouter{menus: map[string][]map[string]string{
		listMenu: {{".id": "*1", "name": "WAN"}, {".id": "*2", "name": "LAN"}},
		filterMenu: {
			{".id": "*A1", "chain": "forward", "action": "passthrough", "dynamic": "true"},
			{".id": "*A2", "chain": "input", "action": "drop", "comment": "Panel access: block router management"},
		},
	}}
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // lives as long as the test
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
			go router.serve(conn)
		}
	}()

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("not a TCP listener")
	}
	client, err := routeros.NewClient(routeros.ConnectionConfig{Address: "127.0.0.1", Port: address.Port, Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return router, client
}

func (r *fakeRouter) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	var words []string
	for {
		word, err := readWord(reader)
		if err != nil {
			return
		}
		if word != "" {
			words = append(words, word)
			continue
		}
		var reply []byte
		for _, sentence := range r.run(words) {
			for _, w := range sentence {
				reply = append(append(reply, encodeLength(len(w))...), w...)
			}
			reply = append(reply, 0)
		}
		if _, err := conn.Write(reply); err != nil {
			return
		}
		words = nil
	}
}

func (r *fakeRouter) run(words []string) [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands++
	if len(words) == 0 {
		return [][]string{{"!done"}}
	}

	slash := strings.LastIndex(words[0], "/")
	menu, verb := words[0][:slash], words[0][slash+1:]
	values := make(map[string]string)
	for _, word := range words[1:] {
		key, value, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(word, "?"), "="), "=")
		values[key] = value
	}
	index := func(id string) int {
		return slices.IndexFunc(r.menus[menu], func(row map[string]string) bool { return row[".id"] == id })
	}

	switch verb {
	case "print":
		var reply [][]string
		for _, row := range r.menus[menu] {
			sentence, match := []string{"!re"}, true
			for key, value := range row {
				sentence = append(sentence, "="+key+"="+value)
			}
			if name, ok := values["list"]; ok {
				match = row["list"] == name
			}
			if match {
				reply = append(reply, sentence)
			}
		}
		return append(reply, []string{"!done"})
	case "add":
		if r.failAdd != "" && values["comment"] == r.failAdd {
			return [][]string{{"!trap", "=message=failure"}, {"!done"}}
		}
		at := len(r.menus[menu])
		if before := values["place-before"]; before != "" {
			at = index(before)
		}
		delete(values, "place-before")
		r.nextID++
		values[".id"] = fmt.Sprintf("*F%d", r.nextID)
		r.menus[menu] = slices.Insert(r.menus[menu], at, values)
		return [][]string{{"!done", "=ret=" + values[".id"]}}
	case "remove":
		r.menus[menu] = slices.Delete(r.menus[menu], index(values[".id"]), index(values[".id"])+1)
	}
	return [][]string{{"!done"}}
}

func (r *fakeRouter) block(list string, addresses ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.menus[addressMenu] = slices.DeleteFunc(r.menus[addressMenu], func(row map[string]string) bool { return row["list"] == list })
	for _, address := range addresses {
		r.nextID++
		r.menus[addressMenu] = append(r.menus[addressMenu], map[string]string{
			".id": fmt.Sprintf("*B%d", r.nextID), "list": list, "address": address, "timeout": "59m",
		})
	}
}

func readWord(reader *bufio.Reader) (string, error) {
	first, err := reader.ReadByte()
	if err != nil {
		return "", err
	}
	length := int(first)
	if first&0xC0 == 0x80 {
		second, err := reader.ReadByte()
		if err != nil {
			return "", err
		}
		length = int(first&^0xC0)<<8 | int(second)
	}
	word := make([]byte, length)
	_, err = io.ReadFull(reader, word)
	return string(word), err
}

func encodeLength(length int) []byte {
	if length < 0x80 {
		return []byte{byte(length)} //nolint:gosec // length < 0x80
	}
	return binary.BigEndian.AppendUint16(nil, uint16(length|0x8000)) //nolint:gosec // the words of the tests are short
}

func comments(rows []map[string]string) []string {
	var found []string
	for _, row := range rows {
		found = append(found, row["comment"])
	}
	return found
}

func TestEnablePutsTheRulesFirst(t *testing.T) {
	router, client := newFakeRouter(t)
	for range 2 { // turning it on again must not add the rules twice
		if err := Enable(client); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{
		"", // RouterOS's own rule
		"NasNet Panel port scan: block internet input",
		"NasNet Panel port scan: block internet forward",
		"NasNet Panel port scan: block home input",
		"NasNet Panel port scan: block home forward",
		"NasNet Panel port scan: detect internet",
		"NasNet Panel port scan: detect home",
		"Panel access: block router management",
	}
	rows := router.menus[filterMenu]
	if got := comments(rows); len(rows) != len(want) || !slices.Equal(got, want) {
		t.Fatalf("rules are\n%s", strings.Join(got, "\n"))
	}

	for _, row := range rows[1:5] {
		if row["action"] != "drop" || row["connection-state"] != "new" || row["src-address-list"] == "" || row["in-interface-list"] == "" {
			t.Errorf("blocks too much: %v", row)
		}
	}
	detect := rows[6]
	for key, value := range map[string]string{
		"action": "add-src-to-address-list", "chain": "input", "protocol": "tcp", "connection-state": "new",
		"psd": "21,3s,3,1", "in-interface-list": "LAN", "address-list": "NasNet-PortScan-Home", "address-list-timeout": "1h",
	} {
		if detect[key] != value {
			t.Errorf("%s of the home rule is %q, not %q", key, detect[key], value)
		}
	}

	if enabled, partial, err := Status(client); err != nil || !enabled || partial {
		t.Errorf("status is %v, %v, %v", enabled, partial, err)
	}
}

func TestStatusReportsAChangedRule(t *testing.T) {
	for _, test := range []struct{ rule, key, value string }{
		{"block internet forward", "disabled", "true"},
		{"block home input", "action", "accept"},
		{"block home input", "src-address-list", ""},
		{"block internet input", "in-interface-list", "LAN"},
		{"detect internet", "action", "passthrough"},
		{"detect home", "psd", ""},
		{"detect home", "address-list", "other"},
		{"detect internet", "dst-port", "22"},
		{"detect internet", "src-port", "1024"},
		{"detect home", "src-address", "192.168.10.5"},
		{"detect home", "dst-address", "192.168.10.1"},
		{"detect home", "in-interface", "ether2"},
		{"block internet forward", "dst-address-list", "other"},
		{"block internet forward", "out-interface", "ether2"},
		{"block internet forward", "out-interface-list", "LAN"},
	} {
		t.Run(test.rule+" "+test.key, func(t *testing.T) {
			router, client := newFakeRouter(t)
			if err := Enable(client); err != nil {
				t.Fatal(err)
			}
			for _, row := range router.menus[filterMenu] {
				if row["comment"] == ruleCommentPrefix+test.rule {
					row[test.key] = test.value
				}
			}
			if enabled, partial, err := Status(client); err != nil || enabled || !partial {
				t.Errorf("status is %v, %v, %v", enabled, partial, err)
			}
		})
	}
}

func TestEnableLeavesNothingBehindWhenItFails(t *testing.T) {
	router, client := newFakeRouter(t)
	router.failAdd = "NasNet Panel port scan: detect home"
	if err := Enable(client); err == nil {
		t.Fatal("no error")
	}
	if len(router.menus[filterMenu]) != 2 {
		t.Errorf("rules are %v", comments(router.menus[filterMenu]))
	}
}

func TestEnableNeedsTheInterfaceLists(t *testing.T) {
	router, client := newFakeRouter(t)
	router.menus[listMenu] = []map[string]string{{".id": "*1", "name": "WAN"}}
	if err := Enable(client); !errors.Is(err, ErrNoInterfaceLists) {
		t.Errorf("error is %v", err)
	}
	if len(router.menus[filterMenu]) != 2 {
		t.Error("the firewall was changed")
	}
}

func TestDisableRemovesOnlyItsOwn(t *testing.T) {
	router, client := newFakeRouter(t)
	if err := Enable(client); err != nil {
		t.Fatal(err)
	}
	router.block("NasNet-PortScan-Internet", "203.0.113.7")
	router.block("NasNet-PortScan-Home", "192.168.10.5")
	router.block("DOMAddList", "198.51.100.0/24")

	if err := Disable(client); err != nil {
		t.Fatal(err)
	}
	if got := comments(router.menus[filterMenu]); len(got) != 2 {
		t.Errorf("rules are %v", got)
	}
	if left := router.menus[addressMenu]; len(left) != 1 || left[0]["list"] != "DOMAddList" {
		t.Errorf("address lists are %v", left)
	}
}

func TestSetKeepsTheSettingAndTheRulesTogether(t *testing.T) {
	_, client := newFakeRouter(t)
	conn := newDB(t)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			if err := Set(t.Context(), client, conn, i%2 == 0); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	enabled, partial, err := Status(client)
	if err != nil || partial {
		t.Fatalf("partial is %v, error is %v", partial, err)
	}
	setting, err := db.GetSetting(t.Context(), conn, SettingKey)
	if err != nil {
		t.Fatal(err)
	}
	if setting.Value != strconv.FormatBool(enabled) {
		t.Errorf("the setting is %s, but the rules are on: %v", setting.Value, enabled)
	}

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Set(t.Context(), client, conn, true); !errors.Is(err, ErrNotSaved) {
		t.Errorf("error is %v", err)
	}
}

func TestRestoreFollowsTheStoredSetting(t *testing.T) {
	router, client := newFakeRouter(t)
	conn := newDB(t)
	restore := func() bool {
		t.Helper()
		if err := Restore(t.Context(), client, conn); err != nil {
			t.Fatal(err)
		}
		enabled, _, err := Status(client)
		if err != nil {
			t.Fatal(err)
		}
		return enabled
	}

	if restore() {
		t.Error("turned on without a stored setting")
	}

	if err := Set(t.Context(), client, conn, true); err != nil {
		t.Fatal(err)
	}
	router.menus[filterMenu] = nil // the reconfiguration removes the rules
	if !restore() {
		t.Error("the rules were not put back")
	}

	if err := Set(t.Context(), client, conn, false); err != nil {
		t.Fatal(err)
	}
	if restore() {
		t.Error("turned on again after the user turned it off")
	}
}

func newDB(t *testing.T) *sqlx.DB {
	t.Helper()
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestSyncNotifications(t *testing.T) {
	router, client := newFakeRouter(t)
	router.menus[leaseMenu] = []map[string]string{{".id": "*1", "address": "192.168.10.5", "host-name": "living-room-tv"}}
	conn := newDB(t)
	update := func() []db.Notification {
		t.Helper()
		if err := SyncNotifications(t.Context(), client, conn); err != nil {
			t.Fatal(err)
		}
		list, err := db.ListNotifications(t.Context(), conn)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	set := func(value string) {
		t.Helper()
		if err := db.UpsertSetting(t.Context(), conn, SettingKey, value); err != nil {
			t.Fatal(err)
		}
	}
	param := func(n *db.Notification, name string) string {
		t.Helper()
		var values map[string]string
		if err := json.Unmarshal([]byte(n.Params), &values); err != nil {
			t.Fatal(err)
		}
		return values[name]
	}

	// off: the router isn't even asked
	router.block("NasNet-PortScan-Internet", "203.0.113.7")
	before := router.commands
	if list := update(); len(list) != 0 || router.commands != before {
		t.Fatalf("off, but got %v after %d commands", list, router.commands-before)
	}

	set("true")
	router.block("NasNet-PortScan-Home", "192.168.10.5")
	list := update()
	if len(list) != 2 {
		t.Fatalf("notifications are %v", list)
	}
	internet, home := &list[0], &list[1]
	if internet.Code != CodeInternet || internet.Severity != db.SeverityInfo || param(internet, "total") != "1" {
		t.Errorf("internet notification is %+v", internet)
	}
	if home.Code != CodeHome || home.Severity != db.SeverityWarning || param(home, "device") != "living-room-tv (192.168.10.5)" {
		t.Errorf("home notification is %+v", home)
	}

	// more scans from the internet update the one that was read, without making it unread
	if err := db.MarkAllNotificationsRead(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	router.block("NasNet-PortScan-Internet", "203.0.113.7", "198.51.100.9")
	list = update()
	if len(list) != 2 || param(&list[0], "total") != "2" || param(&list[0], "address") != "198.51.100.9" || list[0].ReadAt == nil {
		t.Errorf("after a second address: %+v", list)
	}

	// the block ends, and later the device scans again
	router.block("NasNet-PortScan-Home")
	list = update()
	if list[1].ResolvedAt == nil || list[0].ResolvedAt != nil {
		t.Errorf("after the home block ended: %+v", list)
	}
	router.block("NasNet-PortScan-Home", "192.168.10.5")
	if list = update(); len(list) != 3 || list[0].Code != CodeHome || list[0].ReadAt != nil {
		t.Errorf("after a second home scan: %+v", list)
	}

	// the block ended and the device scanned again before anyone looked
	router.block("NasNet-PortScan-Home", "192.168.10.5")
	if list = update(); len(list) != 4 || list[0].ReadAt != nil || list[0].ResolvedAt != nil || list[1].ResolvedAt == nil {
		t.Errorf("after a home scan that followed another: %+v", list)
	}
	if list = update(); len(list) != 4 {
		t.Errorf("the same block was reported twice: %+v", list)
	}

	// turning it off resolves what is open and leaves other notifications alone
	if _, err := db.AddNotification(t.Context(), conn, &db.Notification{Source: "panel", Key: "other", Severity: "info", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	set("false")
	for _, n := range update() {
		if (n.ResolvedAt == nil) != (n.Key == "other") {
			t.Errorf("after turning it off: %+v", n)
		}
	}
}
