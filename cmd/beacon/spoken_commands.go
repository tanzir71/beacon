package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func spokenCommand(arguments []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "people spoken", err)
		return code
	}
	action := "list"
	if len(arguments) > 0 {
		action = arguments[0]
	}
	if len(arguments) > 1 || action != "list" && action != "offer" && action != "join" && action != "cancel" {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "people spoken"))
	}
	for key := range options {
		allowed := key == "--state" || key == "--config" || key == "--lighthouse" && (action == "offer" || action == "join") || (key == "--words" || key == "--name") && action == "join"
		if !allowed {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "people spoken "+action))
		}
	}
	if action == "offer" || action == "join" {
		key, err := hex.DecodeString(options["--lighthouse"])
		if err != nil || len(key) != 32 || hex.EncodeToString(key) != options["--lighthouse"] {
			return fail(2, i18n.Errorf("cli.requiresA64CharacterHexPublicKey", "--lighthouse"))
		}
	}
	if action == "join" {
		if _, err := invite.NormalizeWords(options["--words"]); err != nil || !utf8.ValidString(options["--name"]) || len(options["--name"]) > 4*addressbook.MaxPetnameCharacters || utf8.RuneCountInString(options["--name"]) > addressbook.MaxPetnameCharacters {
			return fail(2, invite.ErrSpoken)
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
	const endpoint = "/_beacon/api/contacts/spoken"
	var result any
	switch action {
	case "list":
		var targets struct {
			Lighthouses []string `json:"lighthouses"`
		}
		err = api.get(ctx, endpoint, &targets)
		result = targets
	case "offer":
		var offer invite.Invitation
		err = api.postJSON(ctx, endpoint+"/offer", map[string]string{"lighthouse": options["--lighthouse"]}, &offer)
		if err == nil {
			_, phraseErr := invite.NormalizeWords(offer.Text)
			if offer.Format != "spoken" || phraseErr != nil || offer.ExpiresAt <= time.Now().Unix() || offer.ExpiresAt > time.Now().Add(invite.SpokenLifetime).Unix() || len(offer.PNG) != 0 {
				err = invite.ErrSpoken
			}
		}
		result = offer
	case "join":
		err = api.post(ctx, endpoint+"/join", map[string]string{"lighthouse": options["--lighthouse"], "words": options["--words"], "petname": options["--name"]})
		result = map[string]bool{"accepted": true, "verified": false}
	case "cancel":
		err = api.post(ctx, endpoint+"/cancel", struct{}{})
		result = map[string]bool{"cancelled": true}
	}
	if err != nil {
		return fail(1, err)
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}
