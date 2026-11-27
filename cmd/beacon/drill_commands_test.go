package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tanzir71/beacon/internal/app/drill"
)

func TestNetworkDrillCommandsUseTheProductionRootAndLeaveSavedSettingsAlone(t *testing.T) {
	application := startPathApplication(t)
	before, err := os.ReadFile(application.Config)
	if err != nil {
		t.Fatal(err)
	}
	call := func(arguments ...string) drill.Snapshot {
		t.Helper()
		var stdout, stderr bytes.Buffer
		arguments = append(arguments, "--state", application.State)
		if code := areaCommand("network", append([]string{"drill"}, arguments...), &stdout, &stderr); code != 0 {
			t.Fatal("drill command failed", code, stderr.String())
		}
		var snapshot drill.Snapshot
		if err := json.Unmarshal(stdout.Bytes(), &snapshot); err != nil || snapshot.Scope != drill.Scope || snapshot.Current == nil {
			t.Fatal("command changed or lost machine drill facts", stdout.String(), err)
		}
		return snapshot
	}
	started := call("start", "--duration", "1m")
	if len(started.Current.ID) != 32 || started.Current.DurationSeconds != 60 {
		t.Fatal("CLI did not admit the chosen duration", started)
	}
	if status := call("status"); status.Current.ID != started.Current.ID {
		t.Fatal("CLI could not recover the root-owned operation")
	}
	stopped := call("stop")
	if stopped.Current.ID != started.Current.ID || stopped.Current.State != "stopping" && stopped.Current.State != "canceled" {
		t.Fatal("CLI claimed a different job or unobserved stop result", stopped)
	}
	after, err := os.ReadFile(application.Config)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("drill commands wrote saved settings", err)
	}
}

func TestDrillCommandRejectsInvalidInputBeforeReadingAppState(t *testing.T) {
	for _, arguments := range [][]string{{"start", "--duration", "0s"}, {"start", "--duration", "601s"}, {"start", "--duration", "5.5s"}, {"status", "--duration", "5s"}, {"stop", "extra"}, {"invalid"}} {
		var stdout, stderr bytes.Buffer
		arguments = append(arguments, "--state", filepath.Join(t.TempDir(), "missing-state.json"))
		if code := areaCommand("network", append([]string{"drill"}, arguments...), &stdout, &stderr); code != 2 || stdout.Len() != 0 {
			t.Fatal("invalid drill input reached app state or reported success", arguments, code, stdout.String(), stderr.String())
		}
	}
}
