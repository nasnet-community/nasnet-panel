package vpn

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/dbsync"
	"nasnet-panel/internal/failover"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/pkg/nasnetapi"
	"nasnet-panel/pkg/routeros"
	"nasnet-panel/pkg/utils"
	"nasnet-panel/pkg/wgcfg"

	"github.com/labstack/echo/v4"
)

func enrollFailover(c echo.Context, client *routeros.Client, name string) string {
	err := failover.Enroll(client, name)
	persistFailover(c, client)
	if err != nil {
		c.Logger().Errorf("Failed to set up the failover of %s: %v", name, err)
		return fmt.Sprintf(failoverEnrollFailedMessage, err)
	}
	return ""
}

func withdrawFailover(c echo.Context, client *routeros.Client, name string) {
	if err := failover.Withdraw(client, name); err != nil {
		c.Logger().Errorf("Failed to remove the failover setup of %s: %v", name, err)
	}
	persistFailover(c, client)
}

func applyCachedPings(client *routeros.Client, clients []routeros.VPNClientInfo) {
	endpoint := client.Endpoint()
	var up []string
	stale := false

	vpnPings.mu.Lock()
	for i := range clients {
		vpn := &clients[i]
		key := endpoint + "|" + vpn.Name
		if vpn.Disabled || !vpn.Running {
			delete(vpnPings.results, key)
			continue
		}
		up = append(up, vpn.Name)
		result, ok := vpnPings.results[key]
		age := time.Since(result.measuredAt)
		if ok && age <= vpnPingMaxAge {
			vpn.PingTime = result.pingTime
			if vpn.Type == "wg" && result.dropped {
				vpn.Running = false
			}
		}
		if !ok || age >= vpnPingRefreshAfter {
			stale = true
		}
	}
	refresh := stale && !vpnPings.refreshing[endpoint]
	if refresh {
		vpnPings.refreshing[endpoint] = true
	}
	vpnPings.mu.Unlock()

	if refresh {
		go refreshPings(client, up)
	}
}

func refreshPings(client *routeros.Client, names []string) {
	endpoint := client.Endpoint()
	defer func() {
		vpnPings.mu.Lock()
		delete(vpnPings.refreshing, endpoint)
		vpnPings.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), vpnPingRefreshTimeout)
	defer cancel()
	bound, release, err := client.Bound(ctx)
	if err != nil {
		log.Printf("failed to connect to the router to ping the VPN clients: %v", err)
		return
	}
	defer release()

	probes, err := failover.ProbeAddresses(bound)
	if err != nil {
		log.Printf("failed to read the failover probe routes: %v", err)
		return
	}
	for _, name := range names {
		pingTime, dropped := measureVPNClient(bound, name, probes[name])
		if ctx.Err() != nil {
			return
		}
		vpnPings.mu.Lock()
		vpnPings.results[endpoint+"|"+name] = vpnPingResult{
			pingTime:   utils.StripPingTimeMicroseconds(pingTime),
			dropped:    dropped,
			measuredAt: time.Now(),
		}
		vpnPings.mu.Unlock()
	}
}

func measureVPNClient(client *routeros.Client, name, probe string) (pingTime string, dropped bool) {
	if probe != "" {
		reachable, _, err := pingVPNClient(client, name, probe)
		if err != nil {
			log.Printf("failed to ping the probe address through %s: %v", name, err)
		} else if !reachable {
			return "", true
		}
	}
	_, pingTime, err := pingVPNClient(client, name, vpnLatencyIP)
	if err != nil {
		log.Printf("failed to measure the latency of %s: %v", name, err)
	}
	return pingTime, false
}

func pingVPNClient(client *routeros.Client, name, address string) (reachable bool, pingTime string, err error) {
	for range vpnPingAttempts {
		reachable, pingTime, err = client.PingFromInterface(name, address)
		if reachable || err != nil {
			break
		}
	}
	return reachable, pingTime, err
}

func startCleanupIfNeeded() {
	ovpnServerPool.cleanupStartedMu.Lock()
	defer ovpnServerPool.cleanupStartedMu.Unlock()

	if ovpnServerPool.cleanupStarted {
		return
	}
	ovpnServerPool.cleanupStarted = true
	go cleanupOvpnServerTasks()
}

func cleanupOvpnServerTasks() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		ovpnServerPool.mu.Lock()
		now := time.Now()
		for id, task := range ovpnServerPool.activeTasks {
			if task.Status == "completed" || task.Status == "error" {
				if now.Sub(task.CompletedTime) > 30*time.Minute {
					delete(ovpnServerPool.activeTasks, id)
				}
			}
		}
		ovpnServerPool.mu.Unlock()
	}
}

func startSstpCleanupIfNeeded() {
	sstpServerPool.cleanupStartedMu.Lock()
	defer sstpServerPool.cleanupStartedMu.Unlock()

	if sstpServerPool.cleanupStarted {
		return
	}
	sstpServerPool.cleanupStarted = true
	go cleanupSstpServerTasks()
}

// sstpServerTaskActive reports whether an SSTP server creation task is
// currently running. HandleDeleteSstpServer checks this before disabling so
// it can't race a concurrent HandleCreateSstpServer task: without it, a
// creation task's own SetSstpServer call could re-enable SSTP (and restore
// its firewall rule) after DELETE had already disabled it.
func sstpServerTaskActive() bool {
	sstpServerPool.mu.RLock()
	defer sstpServerPool.mu.RUnlock()

	for _, task := range sstpServerPool.activeTasks {
		task.mu.RLock()
		running := task.Status == "running"
		task.mu.RUnlock()
		if running {
			return true
		}
	}
	return false
}

func cleanupSstpServerTasks() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		sstpServerPool.mu.Lock()
		now := time.Now()
		for id, task := range sstpServerPool.activeTasks {
			if task.Status == "completed" || task.Status == "error" {
				if now.Sub(task.CompletedTime) > 30*time.Minute {
					delete(sstpServerPool.activeTasks, id)
				}
			}
		}
		sstpServerPool.mu.Unlock()
	}
}

// generateUniqueWireGuardInterfaceName generates a random two-word lowercase
// name with suffix appended (e.g. "-wg-client", "-server"), retrying against
// existing WireGuard interfaces until a non-colliding one is found or
// wireGuardNameGenerationAttempts is exhausted. A lookup failure other than
// "not found" (transport, timeout, authentication) aborts immediately rather
// than being treated as "name available".
func generateUniqueWireGuardInterfaceName(client *routeros.Client, suffix string) (string, error) {
	for i := 0; i < wireGuardNameGenerationAttempts; i++ {
		candidate := utils.GenerateName(2, "-", utils.LowerCase) + suffix
		exists, err := wireGuardInterfaceExists(client, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("failed to generate a unique WireGuard interface name after %d attempts", wireGuardNameGenerationAttempts)
}

// isWireGuardNotFound reports whether err is the "no results found" signal
// GetWireGuard returns when no interface matches, as opposed to a transport,
// timeout, or authentication failure.
func isWireGuardNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no results found")
}

// wireGuardInterfaceExists reports whether a WireGuard interface named name
// already exists. A non-nil error means the lookup itself failed and
// existence could not be determined.
func wireGuardInterfaceExists(client *routeros.Client, name string) (bool, error) {
	_, err := client.GetWireGuard(name)
	if err == nil {
		return true, nil
	}
	if isWireGuardNotFound(err) {
		return false, nil
	}
	return false, err
}

// wireGuardUsedClientAddresses collects every client address already in use
// across peers, as plain IPs (no CIDR suffix), so nextWireGuardClientAddress
// can avoid reassigning one. A peer's ClientAddress may itself hold more than
// one comma-separated value; each is split, trimmed, and reserved on its own,
// with empty entries ignored.
func wireGuardUsedClientAddresses(peers []routeros.WireGuardPeerInfo) map[string]struct{} {
	used := make(map[string]struct{}, len(peers))
	for i := range peers {
		for _, addr := range strings.Split(peers[i].ClientAddress, ",") {
			addr = strings.TrimSpace(addr)
			if addr == "" {
				continue
			}
			if parsedIP, _, err := net.ParseCIDR(addr); err == nil {
				addr = parsedIP.String()
			}
			used[addr] = struct{}{}
		}
	}
	return used
}

// wireGuardHasRecentHandshake reports whether any of the given peers has had
// a handshake within wireGuardRecentHandshakeThreshold, which is treated as
// evidence the WireGuard interface is actively running.
func wireGuardHasRecentHandshake(peers []routeros.WireGuardPeerInfo) bool {
	for i := range peers {
		if peers[i].Disabled {
			continue
		}
		if peers[i].LastHandshake == "" {
			continue
		}
		age := time.Duration(utils.RouterOSDurationSeconds(peers[i].LastHandshake)) * time.Second
		if age <= wireGuardRecentHandshakeThreshold {
			return true
		}
	}
	return false
}

// lockWireGuardInterfacePeers acquires the per-interface lock for
// interfaceName and returns a func that releases it.
func lockWireGuardInterfacePeers(interfaceName string) func() {
	lockAny, _ := wireGuardPeerCreationLocks.LoadOrStore(interfaceName, &sync.Mutex{})
	lock, ok := lockAny.(*sync.Mutex)
	if !ok {
		lock = &sync.Mutex{}
	}
	lock.Lock()
	return lock.Unlock
}

// nextWireGuardClientAddress returns the first unused IPv4 address after the
// WireGuard interface's own address (given as a CIDR, e.g. "10.0.0.1/24"),
// staying within that address's subnet. Used holds the addresses already
// assigned to existing peers (as plain IPs, no CIDR suffix); walking the
// range and skipping those already in use, rather than deriving an address
// solely from the peer count, keeps addresses correct even after peers in
// the middle of the range have been deleted. If used is empty, the result is
// simply the interface's own address + 1. Returns an error once the
// subnet's usable range (up to, but excluding, its broadcast address) is
// exhausted.
func nextWireGuardClientAddress(interfaceCIDR string, used map[string]struct{}) (string, error) {
	ip, ipNet, err := net.ParseCIDR(interfaceCIDR)
	if err != nil {
		return "", fmt.Errorf("invalid interface address %q: %w", interfaceCIDR, err)
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return "", fmt.Errorf("interface address %q is not an IPv4 address", interfaceCIDR)
	}

	ones, _ := ipNet.Mask.Size() // guaranteed 0-32 by net.ParseCIDR
	networkAddr := binary.BigEndian.Uint32(ipNet.IP.To4())
	broadcastAddr := networkAddr | (^uint32(0) >> uint(ones)) //nolint:gosec // G115: ones is 0-32, guaranteed by net.ParseCIDR
	base := uint64(binary.BigEndian.Uint32(ip4))

	// Arithmetic is done in a wider type so a large offset can't silently
	// wrap uint32 and land back inside the subnet's valid range.
	for offset := uint64(1); ; offset++ {
		candidate64 := base + offset
		if candidate64 > uint64(math.MaxUint32) || candidate64 >= uint64(broadcastAddr) {
			return "", fmt.Errorf("no available client IP addresses left in the %s subnet", interfaceCIDR)
		}

		clientIP := make(net.IP, 4)
		binary.BigEndian.PutUint32(clientIP, uint32(candidate64))
		candidateAddr := clientIP.String()
		if _, taken := used[candidateAddr]; !taken {
			return candidateAddr, nil
		}
	}
}

// LaunchOpenVpnServerCreation launches an async OpenVPN server creation task and returns the task ID.
// This is used internally by handlers to create OpenVPN servers asynchronously.
func LaunchOpenVpnServerCreation(client *routeros.Client, req CreateOvpnServerRequest) string {
	startCleanupIfNeeded()

	taskID := fmt.Sprintf("%d", time.Now().Unix())
	task := &OvpnServerTask{
		ID:        taskID,
		Status:    "running",
		Progress:  0,
		StartTime: time.Now(),
	}

	ovpnServerPool.mu.Lock()
	ovpnServerPool.activeTasks[taskID] = task
	ovpnServerPool.mu.Unlock()

	go processOvpnServerTask(client, task, req)

	return taskID
}

func processOvpnServerTask(client *routeros.Client, task *OvpnServerTask, req CreateOvpnServerRequest) {
	defer func() {
		if r := recover(); r != nil {
			task.mu.Lock()
			task.Status = "error"
			task.Error = fmt.Sprintf("Panic: %v", r)
			task.CompletedTime = time.Now()
			task.mu.Unlock()
		}
	}()

	timestamp := fmt.Sprintf("%d", time.Now().Unix())

	updateTask := func(progress int, step string) {
		task.mu.Lock()
		task.Progress = progress
		task.CurrentStep = step
		task.mu.Unlock()
	}

	rollback := func(serverBaseName, poolName string, certs []string) {
		if serverBaseName != "" {
			// Both protocol variants may exist by the time a later stage
			// fails; removing a variant that was never created is a no-op.
			_ = client.RemoveOvpnServer(serverBaseName + "-tcp")
			_ = client.RemoveOvpnServer(serverBaseName + "-udp")

			if rules, err := client.GetFirewallRulesByChain("input"); err == nil {
				for i := range rules {
					if strings.HasPrefix(rules[i].Comment, serverBaseName) {
						_ = client.RemoveFirewallRule(rules[i].ID)
					}
				}
			}

			_, _ = removeVpnServerMangleRules(client, serverBaseName, false)
		}
		if poolName != "" {
			_ = client.RemoveIPPool(poolName)
		}
		for _, certName := range certs {
			_ = client.RemoveCertificate(certName)
			_ = client.RemoveCertificateFiles(certName)
		}
	}

	setError := func(errMsg, serverConfigName string, certs []string) {
		rollback(serverConfigName, "", certs)
		task.mu.Lock()
		task.Status = "error"
		task.Error = errMsg
		task.Progress = 0
		task.CompletedTime = time.Now()
		task.mu.Unlock()
	}

	caName := "ovpn-ca-" + timestamp
	serverName := "ovpn-server-" + timestamp
	clientName := "ovpn-client-" + timestamp

	updateTask(5, "Creating CA certificate")
	caCertParams := routeros.AddCertificateParams{
		Name:       caName,
		CommonName: caName,
		KeySize:    2048,
		DaysValid:  3650,
	}

	_, err := client.AddCertificate(caCertParams)
	if err != nil {
		setError("Failed to create CA certificate: "+err.Error(), "", []string{})
		return
	}

	updateTask(10, "Setting CA certificate key usage")
	if err := client.SetCertificateKeyUsage(caName, []string{
		routeros.KeyUsageKeyCertSign,
		routeros.KeyUsageCRLSign,
	}); err != nil {
		setError("Failed to set CA certificate key usage: "+err.Error(), "", []string{caName})
		return
	}

	updateTask(15, "Signing CA certificate")
	if err := client.SignCertificate(caName); err != nil {
		setError("Failed to sign CA certificate: "+err.Error(), "", []string{caName})
		return
	}

	updateTask(20, "Creating Server certificate")
	serverCertParams := routeros.AddCertificateParams{
		Name:       serverName,
		CommonName: serverName,
		KeySize:    2048,
		DaysValid:  3650,
	}

	_, err = client.AddCertificate(serverCertParams)
	if err != nil {
		setError("Failed to create Server certificate: "+err.Error(), "", []string{caName})
		return
	}

	updateTask(25, "Setting Server certificate key usage")
	if err := client.SetCertificateKeyUsage(serverName, []string{
		routeros.KeyUsageDigitalSignature,
		routeros.KeyUsageKeyEncipherment,
		routeros.KeyUsageTLSServer,
	}); err != nil {
		setError("Failed to set Server certificate key usage: "+err.Error(), "", []string{caName, serverName})
		return
	}

	updateTask(30, "Signing Server certificate")
	if err := client.SignCertificate(serverName, caName); err != nil {
		setError("Failed to sign Server certificate: "+err.Error(), "", []string{caName, serverName})
		return
	}

	updateTask(35, "Creating Client certificate")
	clientCertParams := routeros.AddCertificateParams{
		Name:       clientName,
		CommonName: clientName,
		KeySize:    2048,
		DaysValid:  3650,
	}

	_, err = client.AddCertificate(clientCertParams)
	if err != nil {
		setError("Failed to create Client certificate: "+err.Error(), "", []string{caName, serverName})
		return
	}

	updateTask(40, "Setting Client certificate key usage")
	if err := client.SetCertificateKeyUsage(clientName, []string{
		routeros.KeyUsageTLSClient,
	}); err != nil {
		setError("Failed to set Client certificate key usage: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	updateTask(45, "Signing Client certificate")
	if err := client.SignCertificate(clientName, caName); err != nil {
		setError("Failed to sign Client certificate: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	updateTask(50, "Exporting certificates")
	if err := client.ExportCertificate(caName, ""); err != nil {
		setError("Failed to export CA certificate: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	if err := client.ExportCertificate(serverName, req.ClientCertificatePassword); err != nil {
		setError("Failed to export Server certificate: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	if err := client.ExportCertificate(clientName, req.ClientCertificatePassword); err != nil {
		setError("Failed to export Client certificate: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	clientCertPasswordFile := routeros.NasnetCertificatePath(clientName + "-password.txt")
	if err := client.AddFile(clientCertPasswordFile, req.ClientCertificatePassword); err != nil {
		setError("Failed to save client certificate password: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	serverConfigName := "ovpn-server-" + timestamp

	updateTask(85, "Creating OpenVPN servers")
	tcpPort, err := client.FindNextAvailableOvpnPort(1194, "tcp")
	if err != nil {
		setError("Failed to find available TCP port: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	udpPort, err := client.FindNextAvailableOvpnPort(1194, "udp")
	if err != nil {
		setError("Failed to find available UDP port: "+err.Error(), "", []string{caName, serverName, clientName})
		return
	}

	ovpnServerComment := "Client Certificate Password: " + req.ClientCertificatePassword

	serverConfigNameTCP := serverConfigName + "-tcp"
	_, err = client.AddOvpnServer(routeros.AddOvpnServerConfig{
		Name:              serverConfigNameTCP,
		Port:              tcpPort,
		Mode:              "ip",
		Protocol:          "tcp",
		Certificate:       serverName,
		RequireClientCert: true,
		Auth:              "sha256",
		Cipher:            "aes256-cbc",
		DefaultProfile:    "default",
		RedirectGateway:   "def1",
		Comment:           ovpnServerComment,
	})
	if err != nil {
		setError("Failed to create OpenVPN TCP server: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	serverConfigNameUDP := serverConfigName + "-udp"
	_, err = client.AddOvpnServer(routeros.AddOvpnServerConfig{
		Name:              serverConfigNameUDP,
		Port:              udpPort,
		Mode:              "ip",
		Protocol:          "udp",
		Certificate:       serverName,
		RequireClientCert: true,
		Auth:              "sha256",
		Cipher:            "aes256-cbc",
		DefaultProfile:    "default",
		RedirectGateway:   "def1",
		Comment:           ovpnServerComment,
	})
	if err != nil {
		setError("Failed to create OpenVPN UDP server: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	updateTask(90, "Adding firewall rules")
	// Add firewall filter rule for TCP port
	tcpFwRuleConfig := routeros.FirewallRuleConfig{
		Chain:    "input",
		Action:   "accept",
		Protocol: "tcp",
		DstPort:  fmt.Sprintf("%d", tcpPort),
		Comment:  serverConfigNameTCP,
	}
	_, err = client.AddFirewallRule(tcpFwRuleConfig)
	if err != nil {
		setError("Failed to add firewall rule for OpenVPN TCP: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	// Add firewall filter rule for UDP port
	udpFwRuleConfig := routeros.FirewallRuleConfig{
		Chain:    "input",
		Action:   "accept",
		Protocol: "udp",
		DstPort:  fmt.Sprintf("%d", udpPort),
		Comment:  serverConfigNameUDP,
	}
	_, err = client.AddFirewallRule(udpFwRuleConfig)
	if err != nil {
		setError("Failed to add firewall rule for OpenVPN UDP: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	replyRoutingRuleID, err := client.GetMangleRuleIDByComment("Route VPN Server Replies via Domestic WAN")
	if err != nil {
		setError("Failed to find reply routing mangle rule: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	tcpMangleRuleConfig := routeros.MangleRuleConfig{
		Chain:             "input",
		Action:            "mark-connection",
		Comment:           "Mark Inbound " + serverConfigNameTCP,
		ConnectionState:   "new",
		InIfaceList:       "Domestic-WAN",
		Protocol:          "tcp",
		DstPort:           fmt.Sprintf("%d", tcpPort),
		NewConnectionMark: "conn-vpn-server",
		PassThrough:       true,
		PlaceBefore:       replyRoutingRuleID,
	}
	if _, err := client.AddMangleRule(tcpMangleRuleConfig); err != nil {
		setError("Failed to add mangle rule for OpenVPN TCP: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	udpMangleRuleConfig := routeros.MangleRuleConfig{
		Chain:             "input",
		Action:            "mark-connection",
		Comment:           "Mark Inbound " + serverConfigNameUDP,
		ConnectionState:   "new",
		InIfaceList:       "Domestic-WAN",
		Protocol:          "udp",
		DstPort:           fmt.Sprintf("%d", udpPort),
		NewConnectionMark: "conn-vpn-server",
		PassThrough:       true,
		PlaceBefore:       replyRoutingRuleID,
	}
	if _, err := client.AddMangleRule(udpMangleRuleConfig); err != nil {
		setError("Failed to add mangle rule for OpenVPN UDP: "+err.Error(), serverConfigName, []string{caName, serverName, clientName})
		return
	}

	updateTask(100, "Completed")

	certificateTimestamp, _ := strconv.ParseInt(timestamp, 10, 64)
	createdServers := []db.OvpnServer{
		{Name: serverConfigNameTCP, CertificateTimestamp: certificateTimestamp, Protocol: "tcp", Port: tcpPort, ClientCertificatePassword: req.ClientCertificatePassword, Enabled: true},
		{Name: serverConfigNameUDP, CertificateTimestamp: certificateTimestamp, Protocol: "udp", Port: udpPort, ClientCertificatePassword: req.ClientCertificatePassword, Enabled: true},
	}
	persistCreatedOvpnServers(client, createdServers)

	task.mu.Lock()
	task.Status = "completed"
	task.CompletedTime = time.Now()
	task.Result = map[string]interface{}{
		"certificates": map[string]string{
			"ca":     caName,
			"server": serverName,
			"client": clientName,
		},
		"clientCertificatePasswordFile": clientCertPasswordFile,
		"timestamp":                     timestamp,
		"servers": []map[string]interface{}{
			{
				"name":                     serverConfigNameTCP,
				"port":                     tcpPort,
				"mode":                     "ip",
				"protocol":                 "tcp",
				"certificate":              serverName,
				"requireClientCertificate": true,
				"auth":                     "sha256",
				"cipher":                   "aes256-cbc",
			},
			{
				"name":                     serverConfigNameUDP,
				"port":                     udpPort,
				"mode":                     "ip",
				"protocol":                 "udp",
				"certificate":              serverName,
				"requireClientCertificate": true,
				"auth":                     "sha256",
				"cipher":                   "aes256-cbc",
			},
		},
	}
	task.mu.Unlock()
}

// LaunchSstpServerCreation launches an async SSTP server configuration task and
// returns the task ID. This is used internally by handlers to configure the
// SSTP server asynchronously.
func LaunchSstpServerCreation(client *routeros.Client) string {
	startSstpCleanupIfNeeded()

	taskID := fmt.Sprintf("%d", time.Now().Unix())
	task := &SstpServerTask{
		ID:        taskID,
		Status:    "running",
		Progress:  0,
		StartTime: time.Now(),
	}

	sstpServerPool.mu.Lock()
	sstpServerPool.activeTasks[taskID] = task
	sstpServerPool.mu.Unlock()

	go processSstpServerTask(client, task)

	return taskID
}

func processSstpServerTask(client *routeros.Client, task *SstpServerTask) {
	defer func() {
		if r := recover(); r != nil {
			task.mu.Lock()
			task.Status = "error"
			task.Error = fmt.Sprintf("Panic: %v", r)
			task.CompletedTime = time.Now()
			task.mu.Unlock()
		}
	}()

	updateTask := func(progress int, step string) {
		task.mu.Lock()
		task.Progress = progress
		task.CurrentStep = step
		task.mu.Unlock()
	}

	setError := func(errMsg string, certs []string) {
		for _, certName := range certs {
			_ = client.RemoveCertificate(certName)
		}
		task.mu.Lock()
		task.Status = "error"
		task.Error = errMsg
		task.Progress = 0
		task.CompletedTime = time.Now()
		task.mu.Unlock()
	}

	updateTask(5, "Checking for an existing SSTP server certificate")
	existingCert, err := findExistingSstpServerCertificate(client)
	if err != nil {
		setError("Failed to check existing certificates: "+err.Error(), []string{})
		return
	}

	var caName, serverName, serverCertificatePassword string
	if existingCert != "" {
		serverName = existingCert
		updateTask(60, "Reusing existing SSTP server certificate")
	} else {
		timestamp := fmt.Sprintf("%d", time.Now().Unix())
		caName = "sstp-ca-" + timestamp
		serverName = "sstp-server-" + timestamp
		serverCertificatePassword = utils.RandString(24)

		updateTask(10, "Creating CA certificate")
		caCertParams := routeros.AddCertificateParams{
			Name:       caName,
			CommonName: caName,
			KeySize:    2048,
			DaysValid:  3650,
		}
		if _, err := client.AddCertificate(caCertParams); err != nil {
			setError("Failed to create CA certificate: "+err.Error(), []string{})
			return
		}

		updateTask(20, "Setting CA certificate key usage")
		if err := client.SetCertificateKeyUsage(caName, []string{
			routeros.KeyUsageKeyCertSign,
			routeros.KeyUsageCRLSign,
		}); err != nil {
			setError("Failed to set CA certificate key usage: "+err.Error(), []string{caName})
			return
		}

		updateTask(30, "Signing CA certificate")
		if err := client.SignCertificate(caName); err != nil {
			setError("Failed to sign CA certificate: "+err.Error(), []string{caName})
			return
		}

		updateTask(40, "Creating Server certificate")
		serverCertParams := routeros.AddCertificateParams{
			Name:       serverName,
			CommonName: serverName,
			KeySize:    2048,
			DaysValid:  3650,
		}
		if _, err := client.AddCertificate(serverCertParams); err != nil {
			setError("Failed to create Server certificate: "+err.Error(), []string{caName})
			return
		}

		updateTask(50, "Setting Server certificate key usage")
		if err := client.SetCertificateKeyUsage(serverName, []string{
			routeros.KeyUsageDigitalSignature,
			routeros.KeyUsageKeyEncipherment,
			routeros.KeyUsageTLSServer,
		}); err != nil {
			setError("Failed to set Server certificate key usage: "+err.Error(), []string{caName, serverName})
			return
		}

		updateTask(60, "Signing Server certificate")
		if err := client.SignCertificate(serverName, caName); err != nil {
			setError("Failed to sign Server certificate: "+err.Error(), []string{caName, serverName})
			return
		}

		updateTask(65, "Exporting certificates")
		if err := client.ExportCertificate(caName, ""); err != nil {
			setError("Failed to export CA certificate: "+err.Error(), []string{caName, serverName})
			return
		}
		if err := client.ExportCertificate(serverName, serverCertificatePassword); err != nil {
			setError("Failed to export Server certificate: "+err.Error(), []string{caName, serverName})
			return
		}
	}

	// Only clean up certificates this run created itself; a reused
	// existing certificate predates this task and must not be deleted.
	createdCerts := []string{}
	if existingCert == "" {
		createdCerts = []string{caName, serverName}
	}

	updateTask(75, "Enabling SSTP server")
	sstpConfig := routeros.SstpServerConfig{
		Enabled:                 true,
		Port:                    4433,
		DefaultProfile:          "default",
		Authentication:          "pap,chap,mschap1,mschap2",
		Certificate:             serverName,
		VerifyClientCertificate: false,
		Ciphers:                 "aes256-sha,aes256-gcm-sha384",
	}
	if err := client.SetSstpServer(sstpConfig); err != nil {
		setError("Failed to enable SSTP server: "+err.Error(), createdCerts)
		return
	}

	updateTask(90, "Adding firewall rule")
	fwRuleConfig := routeros.FirewallRuleConfig{
		Chain:           "input",
		Action:          "accept",
		Protocol:        "tcp",
		DstPort:         fmt.Sprintf("%d", sstpConfig.Port),
		InInterfaceList: VpnServerAllowedInterfaceList,
		Comment:         serverName,
	}
	fwRuleID, err := client.AddFirewallRule(fwRuleConfig)
	if err != nil {
		setError("Failed to add firewall rule for SSTP: "+err.Error(), createdCerts)
		return
	}

	replyRoutingRuleID, err := client.GetMangleRuleIDByComment("Route VPN Server Replies via Domestic WAN")
	if err != nil {
		_ = client.RemoveFirewallRule(fwRuleID)
		_ = client.DisableSstpServer(false)
		setError("Failed to find reply routing mangle rule: "+err.Error(), createdCerts)
		return
	}

	mangleRuleConfig := routeros.MangleRuleConfig{
		Chain:             "input",
		Action:            "mark-connection",
		Comment:           "Mark Inbound " + fwRuleConfig.Comment,
		ConnectionState:   "new",
		InIfaceList:       VpnServerAllowedInterfaceList,
		Protocol:          "tcp",
		DstPort:           fmt.Sprintf("%d", sstpConfig.Port),
		NewConnectionMark: "conn-vpn-server",
		PassThrough:       true,
		PlaceBefore:       replyRoutingRuleID,
	}
	if _, err := client.AddMangleRule(mangleRuleConfig); err != nil {
		_ = client.RemoveFirewallRule(fwRuleID)
		_ = client.DisableSstpServer(false)
		setError("Failed to add mangle rule for SSTP: "+err.Error(), createdCerts)
		return
	}

	updateTask(100, "Completed")

	persistCreatedSstpServer(client, &sstpConfig, serverCertificatePassword)

	task.mu.Lock()
	task.Status = "completed"
	task.CompletedTime = time.Now()
	task.Result = map[string]interface{}{
		"enabled": true,
		"certificates": map[string]string{
			"ca":     caName,
			"server": serverName,
		},
		"reusedExistingCertificate": existingCert != "",
		"port":                      sstpConfig.Port,
		"profile":                   sstpConfig.DefaultProfile,
		"authentication":            sstpConfig.Authentication,
		"verifyClientCertificate":   sstpConfig.VerifyClientCertificate,
		"ciphers":                   sstpConfig.Ciphers,
	}
	task.mu.Unlock()
}

// findExistingSstpServerCertificate returns the name of the first certificate
// whose name starts with "sstp-server-" (left over from an earlier SSTP
// server enable), or "" if none exists.
func findExistingSstpServerCertificate(client *routeros.Client) (string, error) {
	certs, err := client.ListCertificates()
	if err != nil {
		return "", err
	}
	for i := range certs {
		if strings.HasPrefix(certs[i].Name, "sstp-server-") {
			return certs[i].Name, nil
		}
	}
	return "", nil
}

// sstpCACertificateName derives the CA certificate name paired with an SSTP
// server certificate at creation time (see processSstpServerTask), e.g.
// "sstp-server-1700000000" -> "sstp-ca-1700000000". Returns "" if
// serverCertName doesn't match the expected "sstp-server-<timestamp>" naming.
func sstpCACertificateName(serverCertName string) string {
	timestamp, ok := strings.CutPrefix(serverCertName, "sstp-server-")
	if !ok {
		return ""
	}
	if _, err := strconv.Atoi(timestamp); err != nil {
		return ""
	}
	return "sstp-ca-" + timestamp
}

// removeVpnServerFirewallRules removes every /ip/firewall/filter input-chain
// rule whose comment starts with prefix (e.g. "sstp-", "l2tp-"), and returns
// the comment of each rule removed.
func removeVpnServerFirewallRules(client *routeros.Client, prefix string) ([]string, error) {
	rules, err := client.GetFirewallRulesByChain("input")
	if err != nil {
		return nil, err
	}

	removed := make([]string, 0)
	for i := range rules {
		if !strings.HasPrefix(rules[i].Comment, prefix) {
			continue
		}
		if err := client.RemoveFirewallRule(rules[i].ID); err != nil {
			return removed, err
		}
		removed = append(removed, rules[i].Comment)
	}
	return removed, nil
}

// removeVpnServerMangleRules removes mangle rules created for a VPN server,
// matched against "Mark Inbound "+serverName. When exact is true, only a rule
// whose comment equals that string is removed (for a single, specific
// server); when exact is false, any rule whose comment has it as a prefix is
// removed (for intentionally matching multiple related rules, e.g. a
// server's -tcp/-udp pair). Returns the removed comments.
func removeVpnServerMangleRules(client *routeros.Client, serverName string, exact bool) ([]string, error) {
	rules, err := client.ListMangleRules()
	if err != nil {
		return nil, err
	}

	target := "Mark Inbound " + serverName
	removed := make([]string, 0)
	for i := range rules {
		matches := rules[i].Comment == target
		if !exact {
			matches = strings.HasPrefix(rules[i].Comment, target)
		}
		if !matches {
			continue
		}
		if err := client.RemoveMangleRule(rules[i].ID); err != nil {
			return removed, err
		}
		removed = append(removed, rules[i].Comment)
	}
	return removed, nil
}

func toVPNUserResponse(s routeros.PPPSecret) VPNUserResponse {
	return VPNUserResponse{
		ID:            s.ID,
		Name:          s.Name,
		Service:       s.Service,
		Profile:       s.Profile,
		Password:      s.Password,
		Disabled:      s.Disabled,
		LimitBytesIn:  s.LimitBytesIn,
		LimitBytesOut: s.LimitBytesOut,
		CallerID:      s.CallerID,
		Routes:        s.Routes,
		Comment:       s.Comment,
	}
}

// ToSSTPClientResponse converts a RouterOS SSTPClientInfo to API SSTPClientResponse.
func ToSSTPClientResponse(sstp *routeros.SSTPClientInfo) SSTPClientResponse {
	return SSTPClientResponse{
		ID:                                 sstp.ID,
		Name:                               sstp.Name,
		Disabled:                           sstp.Disabled,
		Running:                            sstp.Running,
		ConnectTo:                          sstp.ConnectTo,
		Port:                               sstp.Port,
		User:                               sstp.User,
		Password:                           sstp.Password,
		Profile:                            sstp.Profile,
		KeepaliveTimeout:                   sstp.KeepaliveTimeout,
		TLSVersion:                         sstp.TLSVersion,
		VerifyServerCertificate:            sstp.VerifyServerCertificate,
		VerifyServerAddressFromCertificate: sstp.VerifyServerAddressFromCertificate,
		PFS:                                sstp.PFS,
		Ciphers:                            sstp.Ciphers,
		Authentication:                     sstp.Authentication,
		Comment:                            sstp.Comment,
		Status:                             sstp.Status,
		Uptime:                             sstp.Uptime,
		Encoding:                           sstp.Encoding,
		MTU:                                sstp.MTU,
		LocalAddress:                       sstp.LocalAddress,
		RemoteAddress:                      sstp.RemoteAddress,
	}
}

// ToWireGuardInterfaceResponse converts a RouterOS WireGuardInfo to API WireGuardInterfaceResponse.
func ToWireGuardInterfaceResponse(wg *routeros.WireGuardInfo) WireGuardInterfaceResponse {
	return WireGuardInterfaceResponse{
		ID:         wg.ID,
		Name:       wg.Name,
		Port:       wg.ListenPort,
		PrivateKey: wg.PrivateKey,
		PublicKey:  wg.PublicKey,
		Running:    wg.Running,
		Enabled:    !wg.Disabled,
	}
}

// ToWireGuardServerCreateResponse converts a RouterOS WireGuardInfo to API WireGuardServerCreateResponse.
func ToWireGuardServerCreateResponse(wg *routeros.WireGuardInfo) WireGuardServerCreateResponse {
	return WireGuardServerCreateResponse{
		ID:         wg.ID,
		Name:       wg.Name,
		MTU:        wg.MTU,
		ListenPort: wg.ListenPort,
		PublicKey:  wg.PublicKey,
		PrivateKey: wg.PrivateKey,
		Disabled:   wg.Disabled,
		Comment:    wg.Comment,
	}
}

// ToVPNClientResponse converts a RouterOS VPNClientInfo to API VPNClientResponse.
func ToVPNClientResponse(vpn *routeros.VPNClientInfo) VPNClientResponse {
	return VPNClientResponse{
		ID:           vpn.ID,
		Name:         vpn.Name,
		Type:         vpn.Type,
		Protocol:     vpnProtocol(vpn.Type),
		Running:      vpn.Running,
		Disabled:     vpn.Disabled,
		MTU:          vpn.MTU,
		MacAddress:   vpn.MacAddress,
		RxByte:       vpn.RxByte,
		TxByte:       vpn.TxByte,
		Rx:           utils.BytesToSizeString(vpn.RxByte),
		Tx:           utils.BytesToSizeString(vpn.TxByte),
		RxPacket:     vpn.RxPacket,
		TxPacket:     vpn.TxPacket,
		LastLinkUp:   vpn.LastLinkUp,
		LastLinkDown: vpn.LastLinkDown,
		LinkDowns:    vpn.LinkDowns,
		Comment:      vpn.Comment,
		PingTime:     vpn.PingTime,
		PeerCount:    vpn.PeerCount,
	}
}

func vpnProtocol(vpnType string) string {
	if vpnType == routeros.VPNTypeWireGuard {
		return "wireguard"
	}
	protocol := strings.TrimSuffix(strings.TrimSuffix(vpnType, "-out"), "-in")
	if protocol == "ovpn" {
		return "openvpn"
	}
	return protocol
}

// ToVPNClientResponseList converts a list of RouterOS VPNClientInfo to API responses.
func ToVPNClientResponseList(vpns []routeros.VPNClientInfo) []VPNClientResponse {
	response := make([]VPNClientResponse, len(vpns))
	for i := range vpns {
		response[i] = ToVPNClientResponse(&vpns[i])
	}
	return response
}

// ToL2TPClientResponse converts a RouterOS L2TPClientInfo to API L2TPClientResponse.
func ToL2TPClientResponse(l2tp *routeros.L2TPClientInfo) L2TPClientResponse {
	return L2TPClientResponse{
		ID:                l2tp.ID,
		Name:              l2tp.Name,
		Disabled:          l2tp.Disabled,
		Running:           l2tp.Running,
		MaxMTU:            l2tp.MaxMTU,
		MaxMRU:            l2tp.MaxMRU,
		MRRU:              l2tp.MRRU,
		ConnectTo:         l2tp.ConnectTo,
		User:              l2tp.User,
		Password:          l2tp.Password,
		Profile:           l2tp.Profile,
		KeepaliveTimeout:  l2tp.KeepaliveTimeout,
		UsePeerDNS:        l2tp.UsePeerDNS,
		UseIPsec:          l2tp.UseIPsec,
		IPsecSecret:       l2tp.IPsecSecret,
		AllowFastPath:     l2tp.AllowFastPath,
		AddDefaultRoute:   l2tp.AddDefaultRoute,
		DialOnDemand:      l2tp.DialOnDemand,
		Allow:             l2tp.Allow,
		RandomSourcePort:  l2tp.RandomSourcePort,
		L2TPProtoVersion:  l2tp.L2TPProtoVersion,
		L2TPv3DigestHash:  l2tp.L2TPv3DigestHash,
		AddRoutes:         l2tp.AddRoutes,
		Comment:           l2tp.Comment,
		Status:            l2tp.Status,
		Uptime:            l2tp.Uptime,
		Encoding:          l2tp.Encoding,
		MTU:               l2tp.MTU,
		LocalAddress:      l2tp.LocalAddress,
		RemoteAddress:     l2tp.RemoteAddress,
		LocalIPv6Address:  l2tp.LocalIPv6Address,
		RemoteIPv6Address: l2tp.RemoteIPv6Address,
	}
}

// ToWireGuardPeerResponse converts a RouterOS WireGuardPeerInfo to API WireGuardPeerResponse.
func ToWireGuardPeerResponse(peer *routeros.WireGuardPeerInfo) WireGuardPeerResponse {
	persistentKeepalive := ""
	if strings.TrimSpace(peer.PersistentKeepalive) != "" {
		persistentKeepalive = strconv.FormatInt(utils.RouterOSDurationSeconds(peer.PersistentKeepalive), 10)
	}

	return WireGuardPeerResponse{
		ID:                     peer.ID,
		Name:                   peer.Name,
		InterfaceName:          peer.InterfaceName,
		PublicKey:              peer.PublicKey,
		PrivateKey:             peer.PrivateKey,
		EndpointAddress:        peer.EndpointAddress,
		EndpointPort:           peer.EndpointPort,
		CurrentEndpointAddress: peer.CurrentEndpointAddress,
		CurrentEndpointPort:    peer.CurrentEndpointPort,
		AllowedAddresses:       peer.AllowedAddresses,
		PreSharedKey:           peer.PreSharedKey,
		PersistentKeepalive:    persistentKeepalive,
		ClientEndpoint:         peer.ClientEndpoint,
		ClientAllowedAddress:   peer.ClientAllowedAddress,
		LastHandshake:          peer.LastHandshake,
		RxBytes:                peer.RxBytes,
		TxBytes:                peer.TxBytes,
		Rx:                     utils.BytesToSizeString(peer.RxBytes),
		Tx:                     utils.BytesToSizeString(peer.TxBytes),
		Dynamic:                peer.Dynamic,
		Disabled:               peer.Disabled,
	}
}

// ToWireGuardDetailedResponse converts a RouterOS WireGuardInfo and peers to API WireGuardDetailedResponse.
func ToWireGuardDetailedResponse(wg *routeros.WireGuardInfo, peers []routeros.WireGuardPeerInfo) WireGuardDetailedResponse {
	peerResponses := make([]WireGuardPeerResponse, len(peers))
	for i := range peers {
		peerResponses[i] = ToWireGuardPeerResponse(&peers[i])
	}

	return WireGuardDetailedResponse{
		ID:         wg.ID,
		Name:       wg.Name,
		Running:    wg.Running,
		Disabled:   wg.Disabled,
		MTU:        wg.MTU,
		MacAddress: wg.MacAddress,
		PublicKey:  wg.PublicKey,
		PrivateKey: wg.PrivateKey,
		ListenPort: wg.ListenPort,
		Comment:    wg.Comment,
		Peers:      peerResponses,
	}
}

// ToPPPActiveSessionResponse converts a RouterOS PPPActiveSessionInfo to API PPPActiveSessionResponse.
func ToPPPActiveSessionResponse(session *routeros.PPPActiveSessionInfo) PPPActiveSessionResponse {
	return PPPActiveSessionResponse{
		ID:        session.ID,
		Name:      session.Name,
		Service:   session.Service,
		Address:   session.Address,
		CallerID:  session.CallerID,
		Uptime:    session.Uptime,
		Encoding:  session.Encoding,
		SessionID: session.SessionID,
	}
}

// ToPPPActiveSessionResponseList converts a list of RouterOS PPPActiveSessionInfo to API responses.
func ToPPPActiveSessionResponseList(sessions []routeros.PPPActiveSessionInfo) []PPPActiveSessionResponse {
	response := make([]PPPActiveSessionResponse, len(sessions))
	for i := range sessions {
		response[i] = ToPPPActiveSessionResponse(&sessions[i])
	}
	return response
}

// ToActiveWireGuardPeerResponse converts a RouterOS WireGuardPeerInfo to API ActiveWireGuardPeerResponse.
func ToActiveWireGuardPeerResponse(peer *routeros.WireGuardPeerInfo) ActiveWireGuardPeerResponse {
	return ActiveWireGuardPeerResponse{
		ID:               peer.ID,
		Name:             peer.Name,
		InterfaceName:    peer.InterfaceName,
		PublicKey:        peer.PublicKey,
		AllowedAddresses: peer.AllowedAddresses,
		LastHandshake:    utils.FormatRouterOSDuration(peer.LastHandshake),
		RxBytes:          peer.RxBytes,
		TxBytes:          peer.TxBytes,
		Rx:               utils.BytesToSizeString(peer.RxBytes),
		Tx:               utils.BytesToSizeString(peer.TxBytes),
		Dynamic:          peer.Dynamic,
		Disabled:         peer.Disabled,
		ClientAddress:    peer.ClientAddress,
	}
}

// ToActiveVPNConnectionsResponse converts active PPP sessions and all
// WireGuard peers into an ActiveVPNConnectionsResponse. A WireGuard peer is
// included only if its interface name ends in "-server" (a server-side
// interface accepting incoming peers, matching the PPP side's "incoming
// connections only" semantics) and its last handshake is no older than
// activeWireGuardPeerHandshakeMaxAgeSeconds — a peer with no handshake yet,
// or whose handshake is stale, isn't actively connected right now.
func ToActiveVPNConnectionsResponse(sessions []routeros.PPPActiveSessionInfo, peers []routeros.WireGuardPeerInfo) ActiveVPNConnectionsResponse {
	activePeers := make([]ActiveWireGuardPeerResponse, 0, len(peers))
	for i := range peers {
		if !strings.HasSuffix(peers[i].InterfaceName, "-server") {
			continue
		}
		if peers[i].LastHandshake == "" {
			continue
		}
		if utils.RouterOSDurationSeconds(peers[i].LastHandshake) > activeWireGuardPeerHandshakeMaxAgeSeconds {
			continue
		}
		activePeers = append(activePeers, ToActiveWireGuardPeerResponse(&peers[i]))
	}

	return ActiveVPNConnectionsResponse{
		PPPSessions:    ToPPPActiveSessionResponseList(sessions),
		WireGuardPeers: activePeers,
	}
}

// FetchAccount returns the router's VPN account from the NasNet API.
func FetchAccount(ctx context.Context, userID string) (*nasnetapi.VPNAccount, error) {
	ctx, cancel := context.WithTimeout(ctx, vpnAccountTimeout)
	defer cancel()

	return nasnetapi.New(userID).VPN(ctx)
}

// StartClaimRetry starts a goroutine for the router that tries to claim the router's VPN account from the
// NasNet API and apply it 20 seconds after it starts and then every two minutes, until no client that uses
// the shared fallback account is left. A worker that is already running for that router only gets the new
// client, and is kept running if it was about to finish.
func StartClaimRetry(client *routeros.Client) {
	endpoint := client.Endpoint()

	claimRetries.Lock()
	_, running := claimRetries.clients[endpoint]
	claimRetries.clients[endpoint] = client
	claimRetries.Unlock()
	if running {
		return
	}

	go runClaimRetry(endpoint)
}

func runClaimRetry(endpoint string) {
	unfinished := false
	timer := time.NewTimer(claimRetryFirstDelay)
	defer timer.Stop()

	for range timer.C {
		claimRetries.Lock()
		current := claimRetries.clients[endpoint]
		claimRetries.Unlock()
		if current == nil {
			return
		}

		done := false
		if live, err := routeros.GetOrCreateClient(current.ConnectionConfig()); err != nil {
			log.Printf("[claim-retry] %s: failed to connect: %v", endpoint, err)
		} else {
			done = retryClaim(endpoint, live, &unfinished)
		}

		claimRetries.Lock()
		if done && claimRetries.clients[endpoint] == current {
			delete(claimRetries.clients, endpoint)
			claimRetries.Unlock()
			return
		}
		claimRetries.Unlock()
		timer.Reset(claimRetryInterval)
	}
}

func retryClaim(host string, client *routeros.Client, unfinished *bool) (done bool) {
	usesFallback, err := routerUsesFallback(client)
	if err != nil {
		log.Printf("[claim-retry] %s: failed to read the VPN clients: %v", host, err)
		return false
	}
	if !usesFallback && !*unfinished {
		return true
	}

	ctx, cancel := context.WithTimeout(context.Background(), claimRetryAttemptTimeout)
	defer cancel()

	userID, err := common.RouterUserID(client)
	if err != nil {
		log.Printf("[claim-retry] %s: failed to generate the user ID: %v", host, err)
		return false
	}
	account, err := FetchAccount(ctx, userID)
	if err != nil {
		log.Printf("[claim-retry] %s: failed to retrieve the VPN credentials: %v", host, err)
		return false
	}

	changes, err := applyClaim(backgroundContext(ctx), client, account)
	if err != nil {
		log.Printf("[claim-retry] %s: failed to apply the claimed VPN: %v", host, err)
		return false
	}
	*unfinished = slices.ContainsFunc(changes, func(change ClaimVPNChange) bool { return change.Action == claimActionSkipped })
	log.Printf("[claim-retry] %s: claimed the VPN account, %d changes, complete: %t", host, len(changes), !*unfinished)
	if *unfinished {
		return false
	}

	stillFallback, err := routerUsesFallback(client)
	return err == nil && !stillFallback
}

func routerUsesFallback(client *routeros.Client) (bool, error) {
	vpnClients, err := client.ListVPNClients()
	if err != nil {
		return false, err
	}
	for i := range vpnClients {
		if vpnClients[i].Type != routeros.VPNTypeL2TPOut {
			continue
		}
		info, err := client.GetL2TPClientInfo(vpnClients[i].Name)
		if err != nil {
			return false, fmt.Errorf("failed to read the VPN client %s: %w", vpnClients[i].Name, err)
		}
		if failover.UsesFallback(info.User, info.Password) {
			return true, nil
		}
	}
	return false, nil
}

func backgroundContext(ctx context.Context) echo.Context {
	request := (&http.Request{Method: http.MethodPost}).WithContext(ctx)
	return echo.New().NewContext(request, &discardResponseWriter{})
}

func addL2TPInterface(c echo.Context, client *routeros.Client, cfg routeros.AddL2TPClientConfig) error {
	cfg.RandomSourcePort = true
	cfg.AllowFastPath = true
	cfg.Allow = "mschap2,mschap1"
	cfg.ProtoVersion = "l2tpv2"
	if err := client.AddL2TPClient(cfg); err != nil {
		return err
	}

	for _, list := range []string{"WAN", "VPN-WAN"} {
		onList, err := client.InterfaceListMemberExists(list, cfg.Name)
		if err != nil {
			c.Logger().Errorf("Failed to check %s interface list membership: %v", list, err)
			continue
		}
		if onList {
			continue
		}
		if _, err := client.AddInterfaceListMember(list, cfg.Name); err != nil {
			c.Logger().Errorf("Failed to add %s to %s interface list: %v", cfg.Name, list, err)
		}
	}
	return nil
}

func removeL2TPInterface(c echo.Context, client *routeros.Client, name string) error {
	for _, list := range []string{"WAN", "VPN-WAN"} {
		if err := client.RemoveInterfaceListMember(list, name); err != nil {
			c.Logger().Errorf("Failed to remove %s from %s interface list: %v", name, list, err)
		}
	}

	if err := client.RemoveL2TPClient(name); err != nil {
		return err
	}

	withdrawFailover(c, client, name)
	removeL2TPClientFromDB(c, client, name)
	return nil
}

type claimTarget struct {
	server string
	name   string
}

func claimServers(account *nasnetapi.VPNAccount) []string {
	return account.Servers()
}

func claimClientName(number int, taken map[string]bool) string {
	if name := claimClientPrefix + strconv.Itoa(number); !taken[name] {
		return name
	}
	for {
		name := utils.GenerateName(2, "-", utils.LowerCase) + "-l2tp-client"
		if !taken[name] {
			return name
		}
	}
}

// applyClaim brings the router in line with the claimed account: it deletes the clients
// that use the shared fallback account, adds the claimed servers that are missing, and gives
// the claimed clients the failover roles your own clients do not hold. When the account has a
// WireGuard tunnel every server gets a WireGuard client and the account's L2TP clients are
// deleted once their WireGuard replacement works.
func applyClaim(c echo.Context, client *routeros.Client, account *nasnetapi.VPNAccount) ([]ClaimVPNChange, error) {
	servers := claimServers(account)
	if strings.TrimSpace(account.Username) == "" || len(servers) == 0 {
		return nil, errIncompleteClaim
	}

	vpnClients, err := client.ListVPNClients()
	if err != nil {
		return nil, err
	}
	roles, err := failover.Roles(client)
	if err != nil {
		return nil, err
	}

	setups := make([]*nasnetapi.WireGuardSetup, len(servers))
	for i, server := range servers {
		setups[i] = claimWireGuardSetup(account, server)
	}

	claimed := make(map[int]*routeros.L2TPClientInfo, len(servers))
	wgNames := make(map[int]string, len(servers))
	wgPeers := make(map[int]*routeros.WireGuardPeerInfo, len(servers))
	replaced := make(map[int][]string, len(servers))
	var fallbacks []string
	for i := range vpnClients {
		if vpnClients[i].Type == routeros.VPNTypeWireGuard {
			for index, setup := range setups {
				if setup == nil || wgNames[index] != "" {
					continue
				}
				if peer := claimedWireGuardPeer(client, vpnClients[i].Name, setup); peer != nil {
					wgNames[index], wgPeers[index] = vpnClients[i].Name, peer
					break
				}
			}
			continue
		}
		if vpnClients[i].Type != routeros.VPNTypeL2TPOut {
			continue
		}
		info, err := client.GetL2TPClientInfo(vpnClients[i].Name)
		if err != nil {
			continue
		}
		host := strings.TrimSuffix(info.ConnectTo, vrfTunnelEnds)
		index := slices.IndexFunc(servers, func(s string) bool { return strings.EqualFold(s, host) })
		switch {
		case info.User == account.Username && index >= 0 && setups[index] != nil:
			replaced[index] = append(replaced[index], info.Name)
		case info.User == account.Username && index >= 0 && claimed[index] == nil:
			claimed[index] = info
		case failover.UsesFallback(info.User, info.Password):
			fallbacks = append(fallbacks, info.Name)
		}
	}

	isClaimed := make(map[string]bool, len(claimed))
	for _, info := range claimed {
		isClaimed[info.Name] = true
	}
	for _, name := range wgNames {
		isClaimed[name] = true
	}
	for _, names := range replaced {
		for _, name := range names {
			isClaimed[name] = true
		}
	}
	ownRoles := make(map[int]string, len(failover.RoleNames()))
	for name, role := range roles {
		if slot := failover.RoleIndex(role); slot >= 0 && !isClaimed[name] && !slices.Contains(fallbacks, name) {
			ownRoles[slot] = name
		}
	}

	var changes []ClaimVPNChange
	for _, name := range fallbacks {
		if err := removeL2TPInterface(c, client, name); err != nil {
			changes = append(changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Message: "Failed to delete the fallback client: " + err.Error()})
			continue
		}
		changes = append(changes, ClaimVPNChange{Name: name, Action: claimActionDeleted})
	}

	taken := make(map[string]bool)
	if remaining, err := client.ListVPNClients(); err == nil {
		for i := range remaining {
			taken[remaining[i].Name] = true
		}
	}

	targets := make([]claimTarget, 0, len(servers))
	for i, server := range servers {
		if setup := setups[i]; setup != nil {
			name, ready := applyClaimWireGuard(c, client, setup, i, wgNames[i], wgPeers[i], taken, &changes)
			if ready && len(replaced[i]) > 0 && !waitWireGuardHandshake(c.Request().Context(), client, name, setup.PeerPublicKey) {
				changes = append(changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Message: "The WireGuard tunnel did not connect, so the L2TP client is kept"})
				ready = false
			}
			if !ready {
				for _, old := range replaced[i] {
					if slot := failover.RoleIndex(roles[old]); slot >= 0 {
						ownRoles[slot] = old
					}
				}
				continue
			}
			targets = append(targets, claimTarget{server: server, name: name})
			for _, old := range replaced[i] {
				if err := removeL2TPInterface(c, client, old); err != nil {
					changes = append(changes, ClaimVPNChange{Name: old, Action: claimActionSkipped, Message: "Failed to delete the replaced client: " + err.Error()})
					continue
				}
				changes = append(changes, ClaimVPNChange{Name: old, Action: claimActionDeleted})
			}
			continue
		}

		if info := claimed[i]; info != nil {
			targets = append(targets, claimTarget{server: server, name: info.Name})
			if info.Password != account.Password {
				password := account.Password
				if err := client.UpdateL2TPClient(info.Name, routeros.UpdateL2TPClientConfig{Password: &password}); err != nil {
					changes = append(changes, ClaimVPNChange{Name: info.Name, Action: claimActionSkipped, Message: "Failed to update the password: " + err.Error()})
					continue
				}
				persistL2TPClient(c, client, info.Name)
				changes = append(changes, ClaimVPNChange{Name: info.Name, Action: claimActionUpdated})
			}
			continue
		}

		name := claimClientName(i+1, taken)
		if err := addL2TPInterface(c, client, routeros.AddL2TPClientConfig{
			Name:        name,
			ConnectTo:   server,
			User:        account.Username,
			Password:    account.Password,
			ProfileName: claimProfileName,
		}); err != nil {
			changes = append(changes, ClaimVPNChange{Name: server, Action: claimActionSkipped, Message: "Failed to add the client: " + err.Error()})
			continue
		}
		taken[name] = true
		targets = append(targets, claimTarget{server: server, name: name})
		change := ClaimVPNChange{Name: name, Action: claimActionAdded, Message: enrollFailover(c, client, name)}
		persistL2TPClient(c, client, name)
		changes = append(changes, change)
	}

	roleNames := failover.RoleNames()
	desired := make(map[int]string, len(roleNames))
	for slot, name := range ownRoles {
		desired[slot] = name
	}
	next := 0
	for slot := range roleNames {
		if _, taken := desired[slot]; taken || next >= len(targets) {
			continue
		}
		desired[slot] = targets[next].name
		next++
	}
	for slot := range roleNames {
		name, ok := desired[slot]
		if !ok {
			continue
		}
		if err := failover.Assign(client, name, roleNames[slot]); err != nil {
			changes = append(changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Role: roleNames[slot], Message: "Failed to set the failover role: " + err.Error()})
			continue
		}
		if ownRoles[slot] != name && roles[name] != roleNames[slot] {
			changes = append(changes, ClaimVPNChange{Name: name, Action: claimActionRole, Role: roleNames[slot]})
		}
	}
	persistFailover(c, client)

	return changes, nil
}

func waitWireGuardHandshake(ctx context.Context, client *routeros.Client, name, publicKey string) bool {
	ctx, cancel := context.WithTimeout(ctx, claimHandshakeTimeout)
	defer cancel()
	ticker := time.NewTicker(claimHandshakePoll)
	defer ticker.Stop()

	var bound *routeros.Client
	release := func() {}
	releaseCurrent := func() { release() }
	defer releaseCurrent()

	connected := func(peer routeros.WireGuardPeerInfo) bool {
		return peer.PublicKey == publicKey && recentHandshake(peer)
	}
	for {
		if bound == nil {
			if opened, closeBound, err := client.Bound(ctx); err == nil {
				bound, release = opened, closeBound
			}
		}
		if bound != nil {
			peers, err := bound.GetWireGuardPeers(name)
			switch {
			case ctx.Err() != nil:
				return false
			case err != nil:
				release()
				bound, release = nil, func() {}
			case slices.ContainsFunc(peers, connected):
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func recentHandshake(peer routeros.WireGuardPeerInfo) bool {
	if !claimHandshakeAgePattern.MatchString(peer.LastHandshake) {
		return false
	}
	return time.Duration(utils.RouterOSTimeSeconds(peer.LastHandshake))*time.Second <= claimHandshakeMaxAge
}

func applyClaimWireGuard(c echo.Context, client *routeros.Client, setup *nasnetapi.WireGuardSetup, index int, name string, peer *routeros.WireGuardPeerInfo, taken map[string]bool, changes *[]ClaimVPNChange) (string, bool) {
	if name != "" && peer != nil {
		defer persistWireGuardInterface(c, client, name)
		updated, err := syncWireGuardInterface(client, name, setup)
		if err != nil {
			*changes = append(*changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Message: "Failed to update the interface: " + err.Error()})
			return name, false
		}
		if update, needed := wireGuardPeerUpdate(peer, setup); needed {
			if err := client.UpdateWireGuardPeer(peer.ID, update); err != nil {
				*changes = append(*changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Message: "Failed to update the peer: " + err.Error()})
				return name, false
			}
			updated = true
		}
		if updated {
			*changes = append(*changes, ClaimVPNChange{Name: name, Action: claimActionUpdated})
		}
		if wireguard, err := client.GetWireGuard(name); err != nil || wireguard.Disabled || peer.Disabled {
			*changes = append(*changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Message: "The WireGuard client or its peer is disabled, so the L2TP client is kept"})
			return name, false
		}
		return name, true
	}

	name = claimWireGuardName(index+1, taken)
	if err := addWireGuardClient(c, client, name, setup); err != nil {
		*changes = append(*changes, ClaimVPNChange{Name: name, Action: claimActionSkipped, Message: "Failed to add the WireGuard client: " + err.Error()})
		return name, false
	}
	taken[name] = true
	message := enrollFailover(c, client, name)
	*changes = append(*changes, ClaimVPNChange{Name: name, Action: claimActionAdded, Message: message})
	persistWireGuardInterface(c, client, name)
	return name, message == ""
}

var errIncompleteClaim = errors.New("NasNet returned an incomplete VPN account")

func claimWireGuardSetup(account *nasnetapi.VPNAccount, server string) *nasnetapi.WireGuardSetup {
	if len(account.WireGuard) == 0 {
		return nil
	}
	setup, err := account.WireGuardSetup(server)
	if err != nil {
		log.Printf("[claim] the account's WireGuard tunnel to %s is unusable: %v", server, err)
		return nil
	}
	return setup
}

func claimedWireGuardPeer(client *routeros.Client, name string, setup *nasnetapi.WireGuardSetup) *routeros.WireGuardPeerInfo {
	wireguard, err := client.GetWireGuard(name)
	if err != nil || (wireguard.PublicKey != wireGuardPublicKey(setup.PrivateKey) && !strings.HasPrefix(name, claimWireGuardPrefix)) {
		return nil
	}
	peers, err := client.GetWireGuardPeers(name)
	if err != nil {
		return nil
	}
	i := slices.IndexFunc(peers, func(peer routeros.WireGuardPeerInfo) bool {
		return peer.PublicKey == setup.PeerPublicKey && strings.EqualFold(peer.EndpointAddress, setup.Endpoint)
	})
	if i < 0 {
		return nil
	}
	return &peers[i]
}

func syncWireGuardInterface(client *routeros.Client, name string, setup *nasnetapi.WireGuardSetup) (bool, error) {
	wireguard, err := client.GetWireGuard(name)
	if err != nil {
		return false, err
	}
	updated := false
	if wireguard.PublicKey != wireGuardPublicKey(setup.PrivateKey) {
		if err := client.UpdateWireGuardInterface(name, routeros.WireGuardClientConfig{PrivateKey: &setup.PrivateKey}); err != nil {
			return false, err
		}
		updated = true
	}

	addresses, err := client.GetIPAddressesByInterface(name)
	if err != nil {
		return updated, err
	}
	if !slices.ContainsFunc(addresses, func(a routeros.IPAddressInfo) bool { return a.Address == setup.Address }) {
		if _, err := client.AddIPAddress(routeros.IPAddressConfig{Interface: name, Address: setup.Address, Comment: name}); err != nil {
			return updated, err
		}
		updated = true
	}
	for i := range addresses {
		if addresses[i].Address == setup.Address {
			continue
		}
		if err := client.RemoveIPAddress(addresses[i].ID); err != nil {
			return updated, err
		}
		updated = true
	}
	return updated, nil
}

func wireGuardPeerUpdate(peer *routeros.WireGuardPeerInfo, setup *nasnetapi.WireGuardSetup) (routeros.UpdateWireGuardPeerConfig, bool) {
	var update routeros.UpdateWireGuardPeerConfig
	needed := false
	if !sameAllowedAddresses(peer.AllowedAddresses, setup.AllowedAddress) {
		allowed := setup.AllowedAddress
		update.AllowedAddresses = &allowed
		needed = true
	}
	if peer.EndpointPort != setup.EndpointPort {
		port := setup.EndpointPort
		update.EndpointPort = &port
		needed = true
	}
	switch {
	case setup.PresharedKey != "" && peer.PreSharedKey != setup.PresharedKey:
		psk := setup.PresharedKey
		update.PreSharedKey = &psk
		needed = true
	case setup.PresharedKey == "" && peer.PreSharedKey != "":
		update.ClearPreSharedKey = true
		needed = true
	}
	return update, needed
}

func sameAllowedAddresses(current, wanted string) bool {
	split := func(list string) []string {
		parts := strings.Split(list, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		slices.Sort(parts)
		return parts
	}
	return slices.Equal(split(current), split(wanted))
}

func claimWireGuardName(number int, taken map[string]bool) string {
	if name := claimWireGuardPrefix + strconv.Itoa(number); !taken[name] {
		return name
	}
	for {
		name := utils.GenerateName(2, "-", utils.LowerCase) + "-wg-client"
		if !taken[name] {
			return name
		}
	}
}

func addWireGuardClient(c echo.Context, client *routeros.Client, name string, setup *nasnetapi.WireGuardSetup) error {
	config := routeros.WireGuardClientConfig{Name: name, PrivateKey: &setup.PrivateKey, Comment: &name}
	if setup.MTU > 0 {
		config.MTU = &setup.MTU
	}
	wireguard, err := client.CreateWireGuardInterface(config)
	if err != nil {
		return err
	}

	rollback := func(cause error) error {
		if err := client.DeleteWireGuardInterface(wireguard.Name); err != nil {
			c.Logger().Errorf("Failed to remove the incomplete WireGuard interface %s: %v", wireguard.Name, err)
		}
		return cause
	}

	peerName := name + claimWireGuardPeerSuf
	peer := routeros.WireGuardPeerConfig{
		InterfaceName:    wireguard.Name,
		PeerName:         peerName,
		PublicKey:        &setup.PeerPublicKey,
		EndpointAddress:  setup.Endpoint,
		EndpointPort:     setup.EndpointPort,
		AllowedAddresses: strings.Split(setup.AllowedAddress, ","),
		Comment:          &peerName,
	}
	if setup.PresharedKey != "" {
		peer.PresharedKey = &setup.PresharedKey
	}
	if setup.Keepalive > 0 {
		peer.PersistentKeepalive = &setup.Keepalive
	}
	if _, err := client.AddWireGuardPeer(peer); err != nil {
		return rollback(fmt.Errorf("failed to add the peer: %w", err))
	}

	if _, err := client.AddIPAddress(routeros.IPAddressConfig{Interface: wireguard.Name, Address: setup.Address, Comment: name}); err != nil {
		return rollback(fmt.Errorf("failed to add the address: %w", err))
	}

	for _, list := range []string{"WAN", "VPN-WAN"} {
		onList, err := client.InterfaceListMemberExists(list, wireguard.Name)
		if err != nil {
			c.Logger().Errorf("Failed to check %s interface list membership: %v", list, err)
			continue
		}
		if onList {
			continue
		}
		if _, err := client.AddInterfaceListMember(list, wireguard.Name); err != nil {
			c.Logger().Errorf("Failed to add %s to %s interface list: %v", wireguard.Name, list, err)
		}
	}
	return nil
}

func claimWireGuardResponses(account *nasnetapi.VPNAccount) []ClaimWireGuardResponse {
	var responses []ClaimWireGuardResponse
	for _, server := range claimServers(account) {
		if setup := claimWireGuardSetup(account, server); setup != nil {
			responses = append(responses, claimWireGuardResponse(setup))
		}
	}
	return responses
}

func claimWireGuardResponse(setup *nasnetapi.WireGuardSetup) ClaimWireGuardResponse {
	var config strings.Builder
	fmt.Fprintf(&config, "[Interface]\nPrivateKey = %s\nAddress = %s\n", setup.PrivateKey, setup.Address)
	if setup.MTU > 0 {
		fmt.Fprintf(&config, "MTU = %d\n", setup.MTU)
	}
	fmt.Fprintf(&config, "\n[Peer]\nPublicKey = %s\n", setup.PeerPublicKey)
	if setup.PresharedKey != "" {
		fmt.Fprintf(&config, "PresharedKey = %s\n", setup.PresharedKey)
	}
	fmt.Fprintf(&config, "AllowedIPs = %s\nEndpoint = %s\n", strings.ReplaceAll(setup.AllowedAddress, ",", ", "), net.JoinHostPort(setup.Endpoint, strconv.Itoa(setup.EndpointPort)))
	if setup.Keepalive > 0 {
		fmt.Fprintf(&config, "PersistentKeepalive = %d\n", setup.Keepalive)
	}

	return ClaimWireGuardResponse{
		Slot:           setup.Slot,
		PrivateKey:     setup.PrivateKey,
		PresharedKey:   setup.PresharedKey,
		PublicKey:      setup.PeerPublicKey,
		Address:        setup.Address,
		Endpoint:       setup.Endpoint,
		Port:           setup.EndpointPort,
		MTU:            setup.MTU,
		Keepalive:      setup.Keepalive,
		AllowedAddress: setup.AllowedAddress,
		Config:         config.String(),
	}
}

func isWireGuardClientName(name string) bool {
	return dbsync.WireGuardInterfaceType(name) == db.WireGuardTypeClient
}

func vpnClientRank(name string) int {
	if i := slices.Index(vpnClientOrder[:], name); i >= 0 {
		return i
	}
	return len(vpnClientOrder)
}

// wireGuardPublicKey derives the public key of a private key. RouterOS clamps the private keys it stores,
// so a router's private key can differ from the one it was given while its public key stays the same.
func wireGuardPublicKey(privateKey string) string {
	key, err := wgcfg.ParsePrivateKey(privateKey)
	if err != nil || key.IsZero() {
		return ""
	}
	return key.Public().Base64()
}

// SyncEndpointRoutes keeps the routes to the VPN servers matching the VPN clients after a request
// that may have removed a client or changed its server. It runs after the response, and skips the
// request that only enables, renames or assigns a role to a client.
func SyncEndpointRoutes(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		err := next(c)
		method := c.Request().Method
		if method == http.MethodGet || (method == http.MethodPut && c.Path() == vpnClientSettingsPath) {
			return err
		}
		client, clientErr := common.TryGetRouterOSClient(c)
		if clientErr != nil {
			return err
		}
		logger := c.Logger()
		go func() {
			if syncErr := client.SyncVPNEndpointRoutes(); syncErr != nil {
				logger.Errorf("Failed to sync the VPN endpoint routes: %v", syncErr)
			}
		}()
		return err
	}
}
