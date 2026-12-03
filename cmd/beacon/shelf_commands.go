package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/shelf"
)

func shelfCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "bundle shelf", err)
		return code
	}
	options := make(map[string]string)
	var positional []string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--help" || arg == "-h" {
			_, err := io.WriteString(stdout, commandText(stdout, "cli.shelfHelp"))
			if err != nil {
				return fail(1, err)
			}
			return 0
		}
		if !strings.HasPrefix(arg, "--") {
			positional = append(positional, arg)
			continue
		}
		key, value, inline := strings.Cut(arg, "=")
		if key != "--state" && key != "--version" && key != "--checksums" && key != "--signer" {
			return fail(2, i18n.Errorf("cli.unknownOptionUseHelp", key))
		}
		if _, exists := options[key]; exists {
			return fail(2, i18n.Errorf("cli.duplicateOption", key))
		}
		if !inline {
			if len(args) == 0 {
				return fail(2, i18n.Errorf("cli.needsAValue", key))
			}
			value, args = args[0], args[1:]
		}
		if strings.TrimSpace(value) == "" {
			return fail(2, i18n.Errorf("cli.mustNotBeEmpty", key))
		}
		options[key] = value
	}
	if len(positional) == 0 {
		return fail(2, shelf.ErrInvalid)
	}
	action := positional[0]
	wanted := map[string]int{"list": 1, "clear": 1, "import": 2, "pack": 3}[action]
	if wanted == 0 || len(positional) != wanted {
		return fail(2, shelf.ErrInvalid)
	}
	for key := range options {
		if key != "--state" && !(action == "import" && key == "--signer") && !(action == "pack" && (key == "--version" || key == "--checksums")) {
			return fail(2, shelf.ErrInvalid)
		}
	}
	if action == "import" && !shelf.ValidHash(options["--signer"]) || action == "pack" && options["--version"] == "" {
		return fail(2, shelf.ErrInvalid)
	}
	var payload any
	if action == "clear" {
		payload = struct{}{}
	}
	if action == "pack" || action == "import" {
		input, err := filepath.Abs(positional[1])
		if err != nil {
			return fail(2, err)
		}
		if action == "import" {
			payload = map[string]string{"archive_path": input, "signer": options["--signer"]}
		} else {
			output, err := filepath.Abs(positional[2])
			if err != nil {
				return fail(2, err)
			}
			checksums := options["--checksums"]
			if checksums == "" {
				checksums = "checksums.txt"
			}
			payload = map[string]string{"source": input, "destination": output, "checksums": checksums, "version": options["--version"]}
		}
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	api.client.Timeout = 5 * time.Second
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var result any
	if action == "list" {
		var summary shelf.Summary
		err = api.get(call, "/_beacon/api/bundle/shelf", &summary)
		result = summary
	} else {
		var accepted struct {
			ID string `json:"id"`
		}
		err = api.postJSONStatus(call, "/_beacon/api/bundle/shelf-"+action, payload, &accepted, http.StatusAccepted)
		if err == nil && !canonicalDrillJobID(accepted.ID) {
			err = shelf.ErrInvalid
		}
		result = accepted
	}
	if err != nil {
		return fail(1, err)
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}
