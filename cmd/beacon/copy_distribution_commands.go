package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
)

func copyDistributionCommand(args []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int { _, _ = commandPrintf(stderr, "cli.beacon", "sites", err); return code }
	action := args[0]
	want := 2
	if action == "shared-copies" || action == "remote-copies" {
		want = 1
	}
	if len(args) != want {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "sites "+action))
	}
	for key := range options {
		if key != "--state" && (action != "share-copy" || key != "--confirm") && ((action != "remote-copies" && action != "keep-copy") || key != "--peer") && (action != "remote-copies" || key != "--after") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "sites "+action))
		}
	}
	if want == 2 && !snapshot.ValidHash(args[1]) || ((action == "remote-copies" || action == "keep-copy") && !snapshot.ValidHash(options["--peer"])) || options["--after"] != "" && !snapshot.ValidHash(options["--after"]) {
		return fail(2, snapshot.ErrInvalid)
	}
	if action == "share-copy" && options["--confirm"] != "peers" {
		return fail(2, i18n.Errorf("sites.copyShareConsent"))
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	const root = "/_beacon/api/sites/peers"
	var result json.RawMessage
	switch action {
	case "shared-copies":
		err = api.get(ctx, root+"/shared-copies", &result)
	case "share-copy":
		err = api.postJSON(ctx, root+"/share-copy", map[string]any{"id": args[1], "confirmed": true}, &result)
	case "unshare-copy":
		err = api.postJSON(ctx, root+"/stop-copy", map[string]string{"id": args[1]}, &result)
	case "remote-copies":
		err = api.postJSON(ctx, root+"/remote-copies", map[string]string{"provider": options["--peer"], "after": options["--after"]}, &result)
	case "keep-copy":
		err = api.postJSONStatus(ctx, root+"/keep-copy", map[string]string{"provider": options["--peer"], "id": args[1]}, &result, http.StatusAccepted)
	}
	if err != nil {
		return fail(1, err)
	}
	if err = json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}
