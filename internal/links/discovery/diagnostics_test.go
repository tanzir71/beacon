package discovery

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestMonitorJoinedDiagnosticsRetainLanguageAndCauses(t *testing.T) {
	probeCause := errors.New("probe %v {0} বাংলা")
	recoveryCause := errors.New("recovery %s {1} বাংলা")
	monitor := NewMonitor(MonitorOptions{
		ProbeLANIP:      func() (netip.Addr, error) { return netip.Addr{}, probeCause },
		ListenerHealthy: func() bool { return false },
		RecoverListener: func(_ context.Context) error { return recoveryCause },
	})
	err := monitor.Check(t.Context())
	if !errors.Is(err, probeCause) || !errors.Is(err, recoveryCause) {
		t.Fatal("monitor lost diagnostic causes")
	}
	got := i18n.ErrorText("bn-Latn", err)
	if !strings.Contains(got, "LAN address khuje paoa jayni: probe %v {0} বাংলা") || !strings.Contains(got, "HTTP listener abar chalu kora jayni: recovery %s {1} বাংলা") {
		t.Fatalf("joined diagnostics lost language or raw data: %q", got)
	}
}

func TestTailscalePublicationOwnsCopyAndMissingClientDoesNotRun(t *testing.T) {
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	status := TailscaleStatus{BackendState: "Stopped", Message: "legacy %v {0} বাংলা", Copy: i18n.Copy{Key: "notice.rootMissing", Arguments: []string{"original"}}}
	manager.UpdateTailscale(status)
	status.Copy.Arguments[0] = "caller mutation"
	snapshot := manager.Snapshot()
	if snapshot.Tailscale.Copy.Arguments[0] != "original" {
		t.Fatal("publication shares caller arguments")
	}
	endpoint := snapshot.Endpoints("http", 8000)[1]
	endpoint.Copy.Arguments[0] = "endpoint mutation"
	if snapshot.Tailscale.Copy.Arguments[0] != "original" {
		t.Fatal("endpoint shares snapshot arguments")
	}
	snapshot.Tailscale.Copy.Arguments[0] = "reader mutation"
	if manager.Snapshot().Tailscale.Copy.Arguments[0] != "original" {
		t.Fatal("publication shares reader arguments")
	}
	missing, err := ProbeTailscale(t.Context(), TailscaleProbes{
		GOOS: "linux", LookPath: func(string) (string, error) { return "", errors.New("not found") }, Exists: func(string) bool { return false },
		Run: func(context.Context, string, ...string) ([]byte, error) {
			t.Fatal("missing client started a command")
			return nil, nil
		},
	})
	if err != nil || missing.BackendState != "NotInstalled" || missing.Host != "" || !strings.Contains(missing.Localize("bn"), "Tailscale install kora nei") {
		t.Fatalf("missing client facts/copy: %#v %v", missing, err)
	}
	if got := (TailscaleStatus{Message: "legacy %v {0} বাংলা"}).Localize("bn"); got != "legacy %v {0} বাংলা" {
		t.Fatalf("legacy data was interpreted: %q", got)
	}
}
