package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/app/drill"
	"github.com/tanzir71/beacon/internal/i18n"
)

func drillCommand(arguments []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "network drill", err)
		return code
	}
	action := "status"
	if len(arguments) > 0 {
		action = arguments[0]
	}
	if len(arguments) > 1 || action != "start" && action != "status" && action != "stop" {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "network drill"))
	}
	for key := range options {
		if key != "--state" && key != "--config" && (action != "start" || key != "--duration") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "network drill "+action))
		}
	}
	seconds := 60
	if value, chosen := options["--duration"]; chosen {
		duration, err := time.ParseDuration(value)
		if len(value) > 32 || err != nil || duration%time.Second != 0 || duration < drill.MinDurationSeconds*time.Second || duration > drill.MaxDurationSeconds*time.Second {
			return fail(2, drill.ErrDuration)
		}
		seconds = int(duration / time.Second)
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	api.client.Timeout = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	get := func() (drill.Snapshot, error) {
		var snapshot drill.Snapshot
		if err := api.get(ctx, "/_beacon/api/drill", &snapshot); err != nil {
			return snapshot, err
		}
		if !validDrillCommandSnapshot(snapshot) {
			return snapshot, i18n.Errorf("drill.errorResponse")
		}
		return snapshot, nil
	}
	snapshot, err := get()
	if err != nil {
		return fail(1, err)
	}
	if action != "status" {
		var payload any
		if action == "start" {
			if !snapshot.Available {
				return fail(1, drill.ErrUnavailable)
			}
			payload = map[string]int{"duration_seconds": seconds}
		} else {
			if snapshot.Current == nil {
				return fail(1, drill.ErrNotFound)
			}
			payload = map[string]string{"id": snapshot.Current.ID}
		}
		var accepted struct {
			ID string `json:"id"`
		}
		if err := api.postJSONStatus(ctx, "/_beacon/api/drill/"+action, payload, &accepted, http.StatusAccepted); err != nil {
			return fail(1, err)
		}
		if !canonicalDrillJobID(accepted.ID) || action == "stop" && accepted.ID != snapshot.Current.ID {
			return fail(1, i18n.Errorf("drill.errorResponse"))
		}
		snapshot, err = get()
		if err != nil {
			return fail(1, err)
		}
		if snapshot.Current == nil || snapshot.Current.ID != accepted.ID {
			return fail(1, i18n.Errorf("drill.errorChanged"))
		}
	}
	if err := json.NewEncoder(stdout).Encode(snapshot); err != nil {
		return fail(1, err)
	}
	return 0
}

func canonicalDrillJobID(id string) bool {
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == 16 && hex.EncodeToString(decoded) == id
}

func validDrillCommandSnapshot(snapshot drill.Snapshot) bool {
	if snapshot.Scope != drill.Scope || snapshot.MinDurationSeconds != drill.MinDurationSeconds || snapshot.MaxDurationSeconds != drill.MaxDurationSeconds || snapshot.MaxReportEvidence != drill.MaxReportEvidence {
		return false
	}
	current := snapshot.Current
	if current == nil {
		return true
	}
	if !canonicalDrillJobID(current.ID) || current.Scope != drill.Scope || current.DurationSeconds < drill.MinDurationSeconds || current.DurationSeconds > drill.MaxDurationSeconds || current.Remaining < 0 || current.Remaining > current.DurationSeconds || len(current.Before.Evidence) > drill.MaxReportEvidence || len(current.After.Evidence) > drill.MaxReportEvidence || len(current.Answered) > drill.MaxReportEvidence {
		return false
	}
	switch current.State {
	case "preparing", "running", "stopping", "completed", "canceled", "failed":
		return true
	default:
		return false
	}
}
