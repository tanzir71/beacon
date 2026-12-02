package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/router"
)

func routerCommand(arguments []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "network router", err)
		return code
	}
	action := "status"
	if len(arguments) > 0 {
		action = arguments[0]
	}
	if len(arguments) > 1 || action != "status" && action != "start" && action != "stop" {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "network router"))
	}
	for key := range options {
		if key != "--state" && key != "--config" && !(key == "--confirm" && action == "start") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "network router "+action))
		}
	}
	if action == "start" && options["--confirm"] != "router" {
		return fail(2, router.ErrConsent)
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
	const endpoint = "/_beacon/api/network/router"
	var snapshot router.Snapshot
	if action == "status" {
		err = api.get(ctx, endpoint, &snapshot)
	} else {
		var payload any = struct{}{}
		if action == "start" {
			payload = map[string]bool{"confirmed": true}
		}
		err = api.postJSONStatus(ctx, endpoint+"/"+action, payload, &snapshot, http.StatusAccepted)
	}
	if err != nil {
		return fail(1, err)
	}
	if !snapshot.Valid() {
		return fail(1, router.ErrResponse)
	}
	if err := json.NewEncoder(stdout).Encode(snapshot); err != nil {
		return fail(1, err)
	}
	return 0
}
