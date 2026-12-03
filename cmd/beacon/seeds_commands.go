package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func seedCommand(arguments []string, options map[string]string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = commandPrintf(stderr, "cli.beacon", "network seeds", err)
		return code
	}
	if len(arguments) == 0 {
		_, _ = io.WriteString(stderr, commandText(stderr, "seeds.cliHelp"))
		return 2
	}
	action := arguments[0]
	want := 2
	switch action {
	case "list":
		want = 1
	case "review", "import", "sign", "cosign", "export", "enable", "disable":
	default:
		return fail(2, i18n.Errorf("cli.unknownCommandUseHelp", "network seeds "+action))
	}
	if len(arguments) != want {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", "network seeds "+action))
	}
	for key := range options {
		if key != "--state" && key != "--config" && (action != "import" || key != "--confirm") {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, "network seeds "+action))
		}
	}
	validKey := func(key string) bool {
		decoded, err := hex.DecodeString(key)
		return err == nil && len(decoded) == 32 && hex.EncodeToString(decoded) == key
	}
	if action == "import" && !validKey(options["--confirm"]) {
		return fail(2, addressbook.ErrSeedApproval)
	}
	if (action == "enable" || action == "disable" || action == "export") && !validKey(arguments[1]) {
		return fail(2, addressbook.ErrSeedApproval)
	}
	var document []byte
	if action == "review" || action == "import" || action == "sign" || action == "cosign" {
		var err error
		document, err = readSeedCommandFile(arguments[1])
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const root = "/_beacon/api/network/seeds"
	var result json.RawMessage
	switch action {
	case "list":
		err = api.get(ctx, root, &result)
	case "export":
		err = api.get(ctx, root+"/export?key="+url.QueryEscape(arguments[1]), &result)
	case "enable", "disable":
		err = api.postJSON(ctx, root+"/enabled", map[string]any{"key": arguments[1], "enabled": action == "enable"}, &result)
	case "sign":
		err = api.postJSON(ctx, root+"/sign", map[string]any{"manifest": json.RawMessage(document)}, &result)
	case "cosign", "review":
		err = api.postJSON(ctx, root+"/"+action, map[string]any{"bundle": json.RawMessage(document)}, &result)
	case "import":
		err = api.postJSON(ctx, root+"/import", map[string]any{"bundle": json.RawMessage(document), "digest": options["--confirm"], "confirmed": true}, &result)
	}
	if err != nil {
		return fail(1, err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, result); err != nil {
		return fail(1, err)
	}
	compact.WriteByte('\n')
	if _, err := io.Copy(stdout, &compact); err != nil {
		return fail(1, err)
	}
	return 0
}

func readSeedCommandFile(path string) ([]byte, error) {
	// #nosec G304 G703 -- explicit local operator CLI input, never an HTTP path.
	file, err := os.Open(path)
	if err != nil {
		return nil, i18n.Errorf("seeds.errorFile", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, i18n.Errorf("seeds.errorFile", err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > addressbook.MaxSeedBundleBytes+1 {
		return nil, addressbook.ErrSeedBundle
	}
	wire, err := io.ReadAll(io.LimitReader(file, addressbook.MaxSeedBundleBytes+2))
	if err != nil {
		return nil, i18n.Errorf("seeds.errorFile", err)
	}
	if len(wire) > addressbook.MaxSeedBundleBytes+1 {
		return nil, addressbook.ErrSeedBundle
	}
	// A compact CLI export may have one terminal newline outside its JSON bound.
	wire = bytes.TrimSpace(wire)
	if len(wire) == 0 || len(wire) > addressbook.MaxSeedBundleBytes || !json.Valid(wire) {
		return nil, addressbook.ErrSeedBundle
	}
	return wire, nil
}

// postJSON reads the current UI nonce for this one mutation. It never redirects,
// retries a mutation, carries a proxy, or reuses a nonce across publications.
func (api *localAPI) postJSON(ctx context.Context, path string, payload, result any) error {
	return api.postJSONStatus(ctx, path, payload, result, http.StatusOK)
}

func (api *localAPI) postJSONStatus(ctx context.Context, path string, payload, result any, expected int, extra ...int) error {
	var status struct {
		Token string `json:"csrf_token"`
	}
	if err := api.get(ctx, "/_beacon/api/status", &status); err != nil {
		return err
	}
	if status.Token == "" {
		return i18n.Errorf("cli.theRunningBeaconServerDidNotProvideASecurity")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// #nosec G704 -- persisted validated loopback root, no proxy or redirects, fixed Beacon API path.
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, api.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", api.baseURL)
	request.Header.Set("X-Beacon-CSRF", status.Token)
	// #nosec G704 -- same validated loopback authority; operator transport scopes its capability.
	response, err := api.client.Do(request)
	if err != nil {
		return i18n.Errorf("cli.reachTheRunningBeaconServer", err)
	}
	defer func() { _ = response.Body.Close() }()
	accepted := response.StatusCode == expected
	for _, code := range extra {
		accepted = accepted || response.StatusCode == code
	}
	if !accepted {
		return responseError(response)
	}
	wire, err := io.ReadAll(io.LimitReader(response.Body, maximumCLIResponse+1))
	if err != nil {
		return i18n.Errorf("cli.readBeaconResponse", err)
	}
	if len(wire) > maximumCLIResponse || !json.Valid(wire) || strings.TrimSpace(string(wire)) == "null" {
		return i18n.Errorf("cli.invalidOrOversizedBeaconResponseExpectedOneJSONValue")
	}
	if err := json.Unmarshal(wire, result); err != nil {
		return i18n.Errorf("cli.decodeBeaconResponse", err)
	}
	return nil
}
