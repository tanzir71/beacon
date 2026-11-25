package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/launch"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
)

const areaUsage = `Use:
  beacon sites list [--state PATH]
  beacon sites add FOLDER [--config PATH]
  beacon sites remove FOLDER [--config PATH]
  beacon sites rescan [--state PATH]
  beacon sites logs SLUG [--state PATH]
  beacon sites restart SLUG [--state PATH]
  beacon sites open SLUG [--state PATH]
  beacon people list|identity [--state PATH]
  beacon messages list --peer HEX [--state PATH]
  beacon messages send --to HEX --body TEXT [--state PATH]
  beacon network status [--state PATH]

Output is JSON. Logs are the stored command-site snapshot. A restart response
acknowledges the request, not readiness; open requires a currently ready site.
HEX is a 64-character public key. --state and --config
default to Beacon's per-user paths. Options may precede or follow the command.
Site add/remove only change configuration references, never site files; use
sites rescan to refresh the running server. Remove takes a folder, not a slug,
and only removes explicit registrations, not apps discovered under apps_roots.
Message status is the server's stored evidence, not a delivery guarantee.
Use --help for this help. No server discovery or port scanning is performed.
`

// areaCommand is the dispatcher for the four full-app CLI areas.
func areaCommand(area string, arguments []string, stdout, stderr io.Writer) int {
	return areaCommandWithOpener(area, arguments, stdout, stderr, launch.OpenURL)
}

func areaCommandWithOpener(area string, arguments []string, stdout, stderr io.Writer, openURL func(string) error) int {
	fail := func(code int, err error) int {
		if strings.Contains(err.Error(), "HTTP 503") {
			err = fmt.Errorf("unavailable: %w", err)
		}
		_, _ = fmt.Fprintf(stderr, "Beacon %s: %v\n", area, err)
		return code
	}
	if area != "sites" && area != "people" && area != "messages" && area != "network" {
		return fail(2, fmt.Errorf("unknown area %q", area))
	}
	options := make(map[string]string)
	var positional []string
	literal := false
	for len(arguments) > 0 {
		argument := arguments[0]
		arguments = arguments[1:]
		if !literal && (argument == "--help" || argument == "-h") {
			_, err := io.WriteString(stdout, areaUsage)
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
		case "--state", "--config", "--peer", "--to", "--body":
		default:
			return fail(2, fmt.Errorf("unknown option %s; use --help", key))
		}
		if _, duplicate := options[key]; duplicate {
			return fail(2, fmt.Errorf("duplicate option %s", key))
		}
		if !inline {
			if len(arguments) == 0 {
				return fail(2, fmt.Errorf("%s needs a value", key))
			}
			value = arguments[0]
			arguments = arguments[1:]
		}
		if strings.TrimSpace(value) == "" {
			return fail(2, fmt.Errorf("%s must not be empty", key))
		}
		options[key] = value
	}
	if len(positional) == 0 {
		_, _ = io.WriteString(stderr, areaUsage)
		return 2
	}
	action := positional[0]
	command := area + " " + action
	allowed := map[string]bool{"--state": true, "--config": true}
	wantArgs := 1
	switch command {
	case "sites add", "sites remove":
		wantArgs = 2
	case "sites logs", "sites restart", "sites open":
		wantArgs = 2
	case "messages list":
		allowed["--peer"] = true
	case "messages send":
		allowed["--to"], allowed["--body"] = true, true
	case "sites list", "sites rescan", "people list", "people identity", "network status":
	default:
		return fail(2, fmt.Errorf("unknown command %q; use --help", command))
	}
	if len(positional) != wantArgs {
		return fail(2, fmt.Errorf("invalid arguments for %s; use --help", command))
	}
	if command == "sites logs" || command == "sites restart" || command == "sites open" {
		slug := positional[1]
		if slug == "" || len(slug) > 512 || scanner.Slug(slug) != slug {
			return fail(2, errors.New("choose the site's lowercase URL slug from sites list"))
		}
	}
	for key := range options {
		if !allowed[key] {
			return fail(2, fmt.Errorf("%s is not an option for %s", key, command))
		}
	}
	for _, key := range []string{"--peer", "--to"} {
		if (command == "messages list" && key == "--peer") || (command == "messages send" && key == "--to") {
			decoded, err := hex.DecodeString(options[key])
			if err != nil || len(decoded) != 32 {
				return fail(2, fmt.Errorf("%s requires a 64-character hex public key", key))
			}
		}
	}
	if command == "messages send" && (strings.TrimSpace(options["--body"]) == "" || len(options["--body"]) > 32<<10) {
		return fail(2, errors.New("--body requires nonblank text of at most 32 KiB"))
	}
	var result any
	var err error
	if command == "sites add" || command == "sites remove" {
		result, err = areaSiteReference(action, positional[1], options["--config"])
	} else {
		var api *localAPI
		api, err = newLocalAPI(options["--state"])
		if err == nil {
			// Keep every request at the persisted root, including CSRF acquisition.
			// Redirects must not turn a local command into an external request.
			expectedRootURL := api.baseURL
			api.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			api.client.Timeout = 5 * time.Second
			defer api.client.CloseIdleConnections()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			switch command {
			case "sites logs":
				var snapshot supervisor.Snapshot
				err = api.get(ctx, "/_beacon/api/logs/"+positional[1], &snapshot)
				if err == nil && snapshot.Status == "" {
					err = errors.New("the running Beacon server did not provide a command-site log snapshot")
				}
				result = snapshot
			case "sites restart":
				err = api.post(ctx, "/_beacon/api/apps/"+positional[1]+"/restart", struct{}{})
				result = map[string]any{"slug": positional[1], "restart_requested": true}
			case "sites open":
				var site cliApp
				slug := positional[1]
				err = api.get(ctx, "/_beacon/api/apps/"+slug, &site)
				if err == nil {
					var address string
					address, err = readyLocalSiteAddress(expectedRootURL, slug, site)
					if err == nil && openURL == nil {
						err = errors.New("the browser launcher is unavailable")
					} else if err == nil {
						err = openURL(address)
					}
					result = map[string]any{"slug": slug, "url": address, "opened": true}
				}
			case "sites rescan":
				err = api.post(ctx, "/_beacon/api/rescan", struct{}{})
				result = map[string]bool{"rescanned": true}
			case "messages send":
				var status struct {
					CSRFToken string `json:"csrf_token"`
				}
				err = api.get(ctx, "/_beacon/api/status", &status)
				if err == nil && status.CSRFToken == "" {
					err = errors.New("the running Beacon server did not provide a security token")
				}
				if err == nil {
					body, _ := json.Marshal(map[string]string{"recipient": options["--to"], "body": options["--body"]})
					var request *http.Request
					request, err = http.NewRequestWithContext(ctx, http.MethodPost, expectedRootURL+"/_beacon/api/messages", bytes.NewReader(body))
					if err == nil {
						request.Header.Set("Content-Type", "application/json")
						request.Header.Set("Origin", expectedRootURL)
						request.Header.Set("X-Beacon-CSRF", status.CSRFToken)
						result, err = areaMessageResponse(api, request)
					}
				}
			default:
				path := map[string]string{
					"sites list": "/_beacon/api/apps", "people list": "/_beacon/api/people",
					"people identity": "/_beacon/api/people", "network status": "/_beacon/api/services",
					"messages list": "/_beacon/api/messages?peer=" + url.QueryEscape(options["--peer"]),
				}[command]
				var raw json.RawMessage
				err = api.get(ctx, path, &raw)
				result = raw
				if err == nil && area == "people" {
					var snapshot struct {
						Available bool            `json:"available"`
						Identity  json.RawMessage `json:"identity"`
					}
					err = json.Unmarshal(raw, &snapshot)
					if err == nil && !snapshot.Available {
						err = errors.New("people unavailable: no current discovery snapshot")
					}
					if err == nil && action == "identity" {
						if len(snapshot.Identity) == 0 || string(snapshot.Identity) == "null" {
							err = errors.New("local public identity unavailable")
						}
						result = snapshot.Identity
					}
				}
			}
		}
	}
	if err != nil {
		return fail(1, err)
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return fail(1, err)
	}
	return 0
}

// Separate-origin sites need their confirmed child port for absolute paths.
// Only the recorded loopback host and port are accepted; no credentials, query,
// fragment, external authority or unverified status can enter browser navigation.
func readyLocalSiteAddress(root, slug string, site cliApp) (string, error) {
	invalid := errors.New("the site does not have a verified ready local address")
	if site.Slug != slug || site.Status != "ready" || site.URLs.Path != "/"+slug+"/" {
		return "", invalid
	}
	if !site.PrefersOwnPort {
		return root + site.URLs.Path, nil
	}
	parent, err := url.Parse(root)
	if err != nil || site.Port < 1 || site.Port > 65535 {
		return "", invalid
	}
	own := url.URL{Scheme: parent.Scheme, Host: net.JoinHostPort(parent.Hostname(), strconv.Itoa(site.Port)), Path: "/"}
	if own.Host == parent.Host || site.URLs.Own != own.String() {
		return "", invalid
	}
	return own.String(), nil
}

func areaMessageResponse(api *localAPI, request *http.Request) (json.RawMessage, error) {
	// #nosec G704 -- the caller binds this request to the validated persisted loopback root; redirects and proxies are disabled.
	response, err := api.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("reach the running Beacon server: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusAccepted {
		return nil, responseError(response)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumCLIResponse+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maximumCLIResponse || !json.Valid(body) || bytes.Equal(bytes.TrimSpace(body), []byte("null")) {
		return nil, errors.New("invalid or oversized message acceptance response")
	}
	return json.RawMessage(body), nil
}

func areaSiteReference(action, folder, configPath string) (any, error) {
	var err error
	if configPath == "" {
		configPath, err = config.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	var absolute string
	var changed bool
	if action == "add" {
		absolute, changed, err = config.Register(configPath, folder)
	} else {
		absolute, err = filepath.Abs(folder)
		if err != nil {
			return nil, err
		}
		var configuration config.Config
		configuration, err = config.Load(configPath)
		if err != nil {
			return nil, err
		}
		kept := make([]string, 0, len(configuration.Server.RegisteredApps))
		for _, registered := range configuration.Server.RegisteredApps {
			match := filepath.Clean(registered) == absolute
			if runtime.GOOS == "windows" {
				match = strings.EqualFold(filepath.Clean(registered), absolute)
			}
			if match {
				changed = true
			} else {
				kept = append(kept, registered)
			}
		}
		if !changed {
			return nil, fmt.Errorf("folder %q is not explicitly registered; apps_roots discovery is unchanged", absolute)
		}
		configuration.Server.RegisteredApps = kept
		err = config.Save(configPath, configuration)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"action": action, "path": absolute, "changed": changed}, nil
}
