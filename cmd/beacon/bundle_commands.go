package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	application "github.com/tanzir71/beacon/internal/app"
	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/i18n"
)

type bundleCommandStatus struct {
	application.BundleJobStatus
	Error string `json:"error,omitempty"`
}

func readBundlePassphrase(input io.Reader) (string, error) {
	if input == nil {
		return "", i18n.Errorf("cli.bundleStdin")
	}
	wire, err := io.ReadAll(io.LimitReader(input, bundle.MaxPassphraseBytes+1))
	if err != nil {
		return "", i18n.Errorf("cli.bundleInput", err)
	}
	passphrase := string(wire)
	if err := bundle.ValidatePassphrase(passphrase); err != nil {
		return "", err
	}
	return passphrase, nil
}

// The CLI admits root-owned jobs. Ending this command does not implicitly cancel
// a job; its ID/current status can be recovered with the separate status command.
func bundleCommandWithInput(ctx context.Context, arguments []string, input io.Reader, stdout, stderr io.Writer) int {
	if len(arguments) > 0 && arguments[0] == "shelf" {
		return shelfCommand(ctx, arguments[1:], stdout, stderr)
	}
	fail := func(code int, err error) int { _, _ = commandPrintf(stderr, "cli.beacon", "bundle", err); return code }
	options := make(map[string]string)
	var positional []string
	literal := false
	for len(arguments) > 0 {
		argument := arguments[0]
		arguments = arguments[1:]
		if !literal && (argument == "--help" || argument == "-h") {
			_, err := io.WriteString(stdout, commandText(stdout, "cli.bundleHelp"))
			if err == nil {
				_, err = io.WriteString(stdout, commandText(stdout, "cli.shelfHelp"))
			}
			if err != nil {
				return fail(1, err)
			}
			return 0
		}
		if !literal && argument == "--" {
			literal = true
			continue
		}
		if literal || !strings.HasPrefix(argument, "-") {
			positional = append(positional, argument)
			continue
		}
		key, value, inline := strings.Cut(argument, "=")
		switch key {
		case "--messages", "--address-book", "--passphrase-stdin":
			if inline {
				return fail(2, i18n.Errorf("cli.unknownOptionUseHelp", key))
			}
			value = "true"
		case "--state":
			if !inline {
				if len(arguments) == 0 {
					return fail(2, i18n.Errorf("cli.needsAValue", key))
				}
				value, arguments = arguments[0], arguments[1:]
			}
			if strings.TrimSpace(value) == "" {
				return fail(2, i18n.Errorf("cli.mustNotBeEmpty", key))
			}
		default:
			return fail(2, i18n.Errorf("cli.unknownOptionUseHelp", key))
		}
		if _, duplicate := options[key]; duplicate {
			return fail(2, i18n.Errorf("cli.duplicateOption", key))
		}
		options[key] = value
	}
	if len(positional) == 0 {
		_, _ = io.WriteString(stderr, commandText(stderr, "cli.bundleHelp"))
		return 2
	}
	action := positional[0]
	if action != "export" && action != "import" && action != "status" && action != "cancel" {
		return fail(2, i18n.Errorf("cli.bundleArguments"))
	}
	transfer := action == "export" || action == "import"
	if transfer && (len(positional) != 2 || positional[1] == "") || !transfer && len(positional) > 2 {
		return fail(2, i18n.Errorf("cli.bundleArguments"))
	}
	if transfer && options["--passphrase-stdin"] != "true" {
		return fail(2, i18n.Errorf("cli.bundleStdin"))
	}
	if action != "export" && (options["--messages"] != "" || options["--address-book"] != "") || !transfer && options["--passphrase-stdin"] != "" {
		return fail(2, i18n.Errorf("cli.bundleArguments"))
	}
	if action == "export" && options["--messages"] == "" && options["--address-book"] == "" {
		return fail(2, bundle.ErrJobSelection)
	}
	id := "current"
	if !transfer && len(positional) == 2 {
		id = positional[1]
		decoded, err := hex.DecodeString(id)
		if err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != id {
			return fail(2, i18n.Errorf("cli.bundleArguments"))
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(1, err)
	}
	var passphrase, path string
	if transfer {
		var err error
		path, err = filepath.Abs(positional[1])
		if err != nil {
			return fail(2, err)
		}
		passphrase, err = readBundlePassphrase(input)
		if err != nil {
			return fail(2, err)
		}
	}
	api, err := newLocalAPI(options["--state"], commandLocale(stderr))
	if err != nil {
		return fail(1, err)
	}
	defer api.client.CloseIdleConnections()
	api.client.Timeout = 5 * time.Second
	const root = "/_beacon/api/bundle"
	get := func(id string) (bundleCommandStatus, error) {
		call, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var status bundleCommandStatus
		err := api.get(call, root+"/jobs/"+id, &status)
		return status, err
	}
	post := func(action string, payload any) (string, error) {
		call, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var accepted struct {
			ID string `json:"id"`
		}
		err := api.postJSONStatus(call, root+"/"+action, payload, &accepted, http.StatusAccepted)
		if err != nil {
			return "", err
		}
		decoded, err := hex.DecodeString(accepted.ID)
		if err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != accepted.ID {
			return "", i18n.Errorf("cli.bundleResponse")
		}
		return accepted.ID, nil
	}
	write := func(status bundleCommandStatus) int {
		if err := json.NewEncoder(stdout).Encode(status); err != nil {
			return fail(1, err)
		}
		return 0
	}
	if !transfer {
		status, err := get(id)
		if err != nil {
			return fail(1, err)
		}
		if action == "cancel" {
			if _, err := post("cancel", map[string]string{"id": status.ID}); err != nil {
				return fail(1, err)
			}
			status, err = get(status.ID)
			if err != nil {
				return fail(1, err)
			}
		}
		return write(status)
	}
	var payload any
	if action == "export" {
		payload = map[string]any{"messages": options["--messages"] == "true", "address_book": options["--address-book"] == "true", "passphrase": passphrase, "destination": path}
	} else {
		payload = map[string]string{"archive_path": path, "passphrase": passphrase}
	}
	id, err = post(action, payload)
	if err != nil {
		return fail(1, err)
	}
	_, _ = commandPrintf(stderr, "cli.bundleStarted", id)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		status, err := get(id)
		if err != nil {
			return fail(1, i18n.Errorf("cli.bundleJobRead", id, err))
		}
		if status.ID != id {
			return fail(1, i18n.Errorf("cli.bundleResponse"))
		}
		switch status.State {
		case "completed":
			if action == "export" && (!status.Result.Saved || status.Result.Bytes <= 0) {
				return fail(1, i18n.Errorf("cli.bundleResponse"))
			}
			return write(status)
		case "failed", "canceled":
			if code := write(status); code != 0 {
				return code
			}
			return fail(1, i18n.Errorf("cli.bundleJobFailed", id, status.Error))
		case "running", "canceling":
		default:
			return fail(1, i18n.Errorf("cli.bundleResponse"))
		}
		select {
		case <-ctx.Done():
			return fail(1, i18n.Errorf("cli.bundleJobRead", id, ctx.Err()))
		case <-ticker.C:
		}
	}
}
