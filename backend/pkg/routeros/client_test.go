package routeros

import (
	"strings"
	"testing"
)

func TestLoggedCommandsHideTheContainerEnvironment(t *testing.T) {
	sentence := []string{"/container/set", "=.id=*1", "=env=A=b,NASNET_PANEL_TOKEN=secret"}
	logged := strings.Join(loggable(sentence), " ")
	if strings.Contains(logged, "secret") || !strings.Contains(logged, "/container/set =.id=*1") {
		t.Errorf("logged as %q", logged)
	}
	if !strings.HasSuffix(sentence[2], "secret") {
		t.Error("the command itself was changed")
	}
}
