package plugin

import (
	"encoding/json"
	"testing"

	"nasnet-panel/internal/notify"
	"nasnet-panel/internal/pluginapi"
)

func TestHidePanelEnv(t *testing.T) {
	env := "BASE_PATH=/x,NASNET_PANEL_TOKEN=nnp_a_b,NASNET_PANEL_URL=http://192.168.50.2"
	vars := hidePanelEnv(parseEnvPairs(env, env))
	if len(vars) != 1 || vars[0].Key != "BASE_PATH" {
		t.Errorf("got %+v, want only BASE_PATH", vars)
	}
}

func TestManifestPermissions(t *testing.T) {
	var manifest Manifest
	raw := `{"permissions":["notifications:write","routes:write","notifications:write"]}`
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		t.Fatal(err)
	}
	known := pluginapi.KnownPermissions(manifest.Permissions)
	if len(known) != 1 || known[0] != pluginapi.PermissionNotificationsWrite {
		t.Errorf("got %v, want only %s", known, pluginapi.PermissionNotificationsWrite)
	}
}

func TestPluginResultNotifications(t *testing.T) {
	for _, tc := range []struct {
		got            *notify.Notification
		code, severity string
	}{
		{installNotification("Monitor", pluginInstallPhaseDone, "plugin installed"), notify.CodePluginInstalled, "info"},
		{installNotification("Monitor", pluginInstallPhaseError, "boom"), notify.CodePluginInstallFailed, "warning"},
		{updateNotification("Monitor", "1.1.0", pluginUpdatePhaseDone, ""), notify.CodePluginUpdated, "info"},
		{updateNotification("Monitor", "1.1.0", pluginUpdatePhaseUnconfirmed, ""), notify.CodePluginUpdateUnconfirmed, "warning"},
		{updateNotification("Monitor", "1.1.0", pluginUpdatePhaseError, "boom"), notify.CodePluginUpdateFailed, "warning"},
	} {
		if tc.got.Code != tc.code || tc.got.Severity != tc.severity || tc.got.Params["plugin"] != "Monitor" {
			t.Errorf("got %+v, want %s (%s)", tc.got, tc.code, tc.severity)
		}
	}
}

func TestEnvVarCanNotSmuggleInAnother(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{"LOG_LEVEL", "debug", true},
		{"URL", "http://host/?a=b", true},
		{"EMPTY", "", true},
		{"X", "value,NASNET_PANEL_TOKEN=invalid", false},
		{"X,NASNET_PANEL_TOKEN", "invalid", false},
		{"NASNET_PANEL_TOKEN=invalid,X", "", false},
	} {
		if err := checkEnvVar(tc.key, tc.value); (err == nil) != tc.ok {
			t.Errorf("%s=%s: got %v, want ok %v", tc.key, tc.value, err, tc.ok)
		}
	}
}
