package notification_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/handler/notification"
	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/internal/routes"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
)

const pluginAddr = "192.168.50.15:40000"

type api struct {
	t    *testing.T
	echo *echo.Echo
	conn *sqlx.DB
}

func newAPI(t *testing.T) *api {
	t.Helper()
	t.Setenv("ENVIRONMENT", "production")
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	common.SetDatabases(registry)
	t.Cleanup(func() {
		common.SetDatabases(nil)
		_ = registry.Close()
	})
	e := echo.New()
	routes.RegisterRoutes(e)
	return &api{t: t, echo: e, conn: conn}
}

func (a *api) token(pluginID string, permissions ...string) string {
	a.t.Helper()
	token, err := pluginapi.TokenFor("ABCD-1234")
	if err == nil {
		err = pluginapi.Save(a.t.Context(), a.conn, token, &pluginapi.Grant{
			PluginID: pluginID, PluginName: pluginID, Permissions: permissions,
			Addresses: []string{"192.168.50.15", "192.168.50.17"},
		})
	}
	if err != nil {
		a.t.Fatal(err)
	}
	return token
}

func (a *api) callFrom(addr, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, strings.NewReader(body))
	req.RemoteAddr = addr
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.echo.ServeHTTP(rec, req)
	return rec
}

func (a *api) call(method, path, token, body string) *httptest.ResponseRecorder {
	return a.callFrom(pluginAddr, method, path, token, body)
}

const endpoint = "/api/plugin-api/notifications"

func TestPluginAccess(t *testing.T) {
	a := newAPI(t)
	writer := a.token("monitor", pluginapi.PermissionNotificationsWrite)
	reader := a.token("telegram", pluginapi.PermissionNotificationsRead)
	if strings.Contains(strings.ToLower(writer), "abcd1234") {
		t.Error("the token gives away the router's system ID")
	}
	parts := strings.Split(writer, "_")
	other := parts[0] + "_0000000000000000_" + parts[2]
	body := `{"code":"hello"}`

	for _, tc := range []struct {
		name, addr, method, path, token string
		want                            int
	}{
		{"writer adds", pluginAddr, "POST", endpoint, writer, 200},
		{"writer resolves", pluginAddr, "DELETE", endpoint + "/some-key", writer, 200},
		{"writer can't read", pluginAddr, "GET", endpoint, writer, 403},
		{"reader reads", pluginAddr, "GET", endpoint, reader, 200},
		{"reader can't add", pluginAddr, "POST", endpoint, reader, 403},
		{"reader can't resolve", pluginAddr, "DELETE", endpoint + "/some-key", reader, 403},
		{"no token", pluginAddr, "POST", endpoint, "", 401},
		{"garbage token", pluginAddr, "POST", endpoint, "nnp_abcd1234_zz", 401},
		{"token for an unknown router", pluginAddr, "POST", endpoint, other, 401},
		{"from the plugin's second address", "192.168.50.17:40000", "POST", endpoint, writer, 200},
		{"from the plugin over IPv6-mapped IPv4", "[::ffff:192.168.50.15]:40000", "POST", endpoint, writer, 200},
		{"stolen by another plugin", "192.168.50.16:40000", "POST", endpoint, writer, 403},
		{"valid token from the LAN", "192.168.10.20:40000", "POST", endpoint, writer, 403},
		{"plugin token on the panel's own API", pluginAddr, "GET", "/api/notifications", reader, 401},
	} {
		if rec := a.callFrom(tc.addr, tc.method, tc.path, tc.token, body); rec.Code != tc.want {
			t.Errorf("%s: got %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestForwardingHeadersDoNotOpenThePluginAPI(t *testing.T) {
	a := newAPI(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, endpoint, strings.NewReader(`{"code":"hello"}`))
	req.RemoteAddr = "192.168.10.20:40000"
	req.Header.Set(echo.HeaderXForwardedFor, "192.168.50.15")
	req.Header.Set(echo.HeaderXRealIP, "192.168.50.15")
	req.Header.Set(echo.HeaderAuthorization, "Bearer "+a.token("monitor", pluginapi.PermissionNotificationsWrite))
	rec := httptest.NewRecorder()
	a.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403", rec.Code)
	}
}

func TestReplacedAndRevokedTokensStopWorking(t *testing.T) {
	a := newAPI(t)
	old := a.token("monitor", pluginapi.PermissionNotificationsWrite)
	current := a.token("monitor", pluginapi.PermissionNotificationsWrite)
	if rec := a.call("POST", endpoint, old, `{"code":"x"}`); rec.Code != 401 {
		t.Errorf("replaced token: got %d, want 401", rec.Code)
	}
	if rec := a.call("POST", endpoint, current, `{"code":"x"}`); rec.Code != 200 {
		t.Errorf("current token: got %d, want 200", rec.Code)
	}
	if err := db.DeletePluginToken(t.Context(), a.conn, "monitor"); err != nil {
		t.Fatal(err)
	}
	if rec := a.call("POST", endpoint, current, `{"code":"x"}`); rec.Code != 401 {
		t.Errorf("revoked token: got %d, want 401", rec.Code)
	}
}

func TestPluginReadsThePanelsNotifications(t *testing.T) {
	a := newAPI(t)
	first, err := db.AddNotification(t.Context(), a.conn, &db.Notification{
		Source: "panel", Severity: "info", Title: "Updated", Code: "plugin.updated", Params: `{"plugin":"Monitor"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	writer := a.token("monitor", pluginapi.PermissionNotificationsWrite)
	reader := a.token("telegram", pluginapi.PermissionNotificationsRead)
	// A source in the body must not let a plugin pose as the panel.
	if rec := a.call("POST", endpoint, writer, `{"code":"offline","params":{"name":"dish"},"severity":"critical","source":"panel"}`); rec.Code != 200 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}

	read := func(query string) []notification.Notification {
		t.Helper()
		rec := a.call("GET", endpoint+query, reader, "")
		var response struct{ Data []notification.Notification }
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || rec.Code != 200 {
			t.Fatalf("read %s: %d %s", query, rec.Code, rec.Body)
		}
		return response.Data
	}
	all := read("")
	if len(all) != 2 || all[0].Source != "panel" || string(all[0].Params) != `{"plugin":"Monitor"}` {
		t.Fatalf("got %+v", all)
	}
	if all[1].Source != "monitor" || all[1].Severity != "critical" || all[1].Read ||
		all[1].Code != "offline" || string(all[1].Params) != `{"name":"dish"}` {
		t.Errorf("got %+v", all[1])
	}
	if after := read("?after=" + all[0].ID); len(after) != 1 || after[0].ID != all[1].ID {
		t.Errorf("after %d: got %+v", first.ID, after)
	}
	for _, query := range []string{"?after=x", "?after=-1", "?limit=0", "?limit=201"} {
		if rec := a.call("GET", endpoint+query, reader, ""); rec.Code != 400 {
			t.Errorf("%s: got %d, want 400", query, rec.Code)
		}
	}
}

func TestPluginNotificationIsChecked(t *testing.T) {
	a := newAPI(t)
	writer := a.token("monitor", pluginapi.PermissionNotificationsWrite)
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"longest Persian param", `{"code":"x","params":{"name":"` + strings.Repeat("ا", 200) + `"}}`, 200},
		{"long param", `{"code":"x","params":{"name":"` + strings.Repeat("ا", 201) + `"}}`, 400},
		{"bad param name", `{"code":"x","params":{"a.b":"c"}}`, 400},
		{"param that is no text", `{"code":"x","params":{"name":{"a":"b"}}}`, 400},
		{"many params", `{"code":"x","params":{"a":"","b":"","c":"","d":"","e":"","f":"","g":"","h":"","i":"","j":"","k":""}}`, 400},
		{"text instead of a code", `{"title":"Hello","message":"There"}`, 400},
		{"code of another scope", `{"code":"plugin.installed"}`, 400},
		{"long code", `{"code":"` + strings.Repeat("a", 65) + `"}`, 400},
		{"unknown severity", `{"code":"x","severity":"fatal"}`, 400},
		{"bad key", `{"code":"x","key":"a/b"}`, 400},
		{"not JSON", `{`, 400},
		{"huge body", `{"code":"` + strings.Repeat("a", 17<<10) + `"}`, 413},
	} {
		if rec := a.call("POST", endpoint, writer, tc.body); rec.Code != tc.want {
			t.Errorf("%s: got %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestPluginWritesAreRateLimited(t *testing.T) {
	a := newAPI(t)
	noisy := a.token("noisy", pluginapi.PermissionNotificationsWrite)
	quiet := a.token("quiet", pluginapi.PermissionNotificationsWrite)
	limited := false
	for range 30 {
		limited = limited || a.call("POST", endpoint, noisy, `{"code":"x"}`).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Error("30 posts in a row were all accepted")
	}
	if rec := a.call("POST", endpoint, quiet, `{"code":"x"}`); rec.Code != 200 {
		t.Errorf("another plugin was limited too: %d", rec.Code)
	}
}

func TestHugeBodyWithoutLengthIsTooLarge(t *testing.T) {
	a := newAPI(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, endpoint,
		strings.NewReader(`{"code":"`+strings.Repeat("a", 17<<10)+`"}`))
	req.ContentLength = -1
	req.RemoteAddr = pluginAddr
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set(echo.HeaderAuthorization, "Bearer "+a.token("monitor", pluginapi.PermissionNotificationsWrite))
	rec := httptest.NewRecorder()
	a.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("got %d, want 413", rec.Code)
	}
}
