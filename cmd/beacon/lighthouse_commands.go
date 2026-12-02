package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/lighthouse"
	"github.com/tanzir71/beacon/internal/links/policy"
)

func lighthouseCommand(arguments []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "network lighthouse", err)
		return code
	}
	action := "status"
	if len(arguments) > 0 {
		action = arguments[0]
	}
	if len(arguments) > 1 || action != "status" && action != "start" && action != "stop" {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "network lighthouse"))
	}
	for key := range options {
		if key != "--state" && key != "--config" && (action != "start" || key != "--role" && key != "--confirm") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "network lighthouse "+action))
		}
	}
	if action == "start" {
		if options["--role"] != lighthouse.Rendezvous {
			return fail(2, lighthouse.ErrRole)
		}
		if options["--confirm"] != lighthouse.Rendezvous {
			return fail(2, lighthouse.ErrConsent)
		}
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	api.client.Timeout = 5 * time.Second
	api.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const endpoint = "/_beacon/api/network/lighthouse"
	var snapshot lighthouse.Snapshot
	if action == "status" {
		err = api.get(ctx, endpoint, &snapshot)
	} else {
		var payload any = struct{}{}
		if action == "start" {
			payload = map[string]any{"role": lighthouse.Rendezvous, "confirmed": true}
		}
		err = api.postJSONStatus(ctx, endpoint+"/"+action, payload, &snapshot, http.StatusAccepted)
	}
	if err != nil {
		return fail(1, err)
	}
	if !validLighthouseSnapshot(snapshot) {
		return fail(1, i18n.Errorf("lighthouse.errorResponse"))
	}
	if err := json.NewEncoder(stdout).Encode(snapshot); err != nil {
		return fail(1, err)
	}
	return 0
}

func validLighthouseSnapshot(s lighthouse.Snapshot) bool {
	if s.Role != lighthouse.Rendezvous || s.ConnectionLimit != policy.MaxConnections && s.ConnectionLimit != policy.LighthouseConnections || s.Connections < 0 || s.Connections > policy.LighthouseConnections || s.WANConnections < 0 || s.WANConnections > s.Connections {
		return false
	}
	if s.Active {
		return s.Available && s.Enabled && s.Generation > 0 && s.ActiveGeneration == s.Generation && s.ConnectionLimit == policy.LighthouseConnections && s.Records.Available
	}
	return s.ActiveGeneration == 0
}
