package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/squares"
)

func squareSiteCommand(args []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int { _, _ = commandPrintf(stderr, "cli.beacon", "sites", err); return code }
	action := args[0]
	isCopy := action == "square-copy-share" || action == "square-copy-stop" || action == "square-copy-shared"
	if action != "square-share" && action != "square-stop" && action != "square-shared" && !isCopy {
		return fail(2, i18n.Errorf("cli.unknownCommandUseHelp", "sites "+action))
	}
	want := 3
	if action == "square-shared" || action == "square-copy-shared" {
		want = 1
	}
	if len(args) != want {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "sites "+action))
	}
	for key := range options {
		if key != "--state" && ((action != "square-share" && action != "square-copy-share") || key != "--confirm") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "sites "+action))
		}
	}
	if want == 3 && ((!isCopy && !squares.ValidSlug(args[1]) || isCopy && !squares.ValidID(args[1])) || !squares.ValidScope(args[2])) {
		return fail(2, squares.ErrScope)
	}
	if (action == "square-share" || action == "square-copy-share") && options["--confirm"] != "public" {
		if isCopy {
			return fail(2, i18n.Errorf("sites.squareCopyConsent"))
		}
		return fail(2, i18n.Errorf("sites.squareConsent"))
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	root := "/_beacon/api/sites/peers/squares"
	if isCopy {
		root = "/_beacon/api/sites/peers/square-copies"
	}
	key := "slug"
	if isCopy {
		key = "id"
	}
	var result json.RawMessage
	switch action {
	case "square-shared", "square-copy-shared":
		err = api.get(ctx, root, &result)
	case "square-share", "square-copy-share":
		err = api.postJSONStatus(ctx, root+"/share", map[string]any{key: args[1], "scope": args[2], "confirmed": true}, &result, http.StatusAccepted)
	case "square-stop", "square-copy-stop":
		err = api.postJSON(ctx, root+"/stop", map[string]string{key: args[1], "scope": args[2]}, &result)
	}
	if err != nil {
		return fail(1, err)
	}
	if err = json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}
