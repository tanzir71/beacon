package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/launch"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
)

// areaCommand is the dispatcher for the four full-app CLI areas.
func areaCommand(area string, arguments []string, stdout, stderr io.Writer) int {
	return areaCommandWithOpener(area, arguments, stdout, stderr, launch.OpenURL)
}

func areaCommandWithOpener(area string, arguments []string, stdout, stderr io.Writer, openURL func(string) error) int {
	fail := func(code int, err error) int {
		if strings.Contains(err.Error(), "HTTP 503") {
			err = i18n.Errorf("cli.unavailable", err)
		}
		_, _ = commandPrintf(stderr, "cli.beacon", area, err)
		return code
	}
	if area != "sites" && area != "people" && area != "messages" && area != "network" {
		return fail(2, i18n.Errorf("cli.unknownArea", area))
	}
	options := make(map[string]string)
	var positional []string
	literal := false
	for len(arguments) > 0 {
		argument := arguments[0]
		arguments = arguments[1:]
		if !literal && (argument == "--help" || argument == "-h") {
			help := "cli.areaHelp"
			if area == "messages" && len(positional) > 0 && positional[0] == "squares" {
				help = "squares.cliHelp"
			}
			if area == "messages" && len(positional) > 0 && positional[0] == "files" {
				help = "cli.attachmentHelp"
			}
			if area == "network" && len(positional) > 0 && positional[0] == "seeds" {
				help = "seeds.cliHelp"
			}
			if area == "network" && len(positional) > 0 && positional[0] == "drill" {
				help = "drill.cliHelp"
			}
			if area == "network" && len(positional) > 0 && positional[0] == "lighthouse" {
				help = "lighthouse.cliHelp"
			}
			if area == "network" && len(positional) > 0 && positional[0] == "router" {
				help = "router.cliHelp"
			}
			if area == "people" && len(positional) > 0 && positional[0] == "spoken" {
				help = "contacts.spokenCLIHelp"
			}
			_, err := io.WriteString(stdout, commandText(stdout, help))
			if err == nil && area == "messages" && help == "cli.areaHelp" {
				_, err = io.WriteString(stdout, commandText(stdout, "squares.cliHelp"))
				if err == nil {
					_, err = io.WriteString(stdout, commandText(stdout, "cli.attachmentHelp"))
				}
			}
			if err == nil && area == "network" && help == "cli.areaHelp" {
				_, err = io.WriteString(stdout, commandText(stdout, "safety.cautiousCLIHelp"))
			}
			if err == nil && area == "sites" {
				_, err = io.WriteString(stdout, commandText(stdout, "cli.siteCopiesHelp"))
				if err == nil {
					_, err = io.WriteString(stdout, commandText(stdout, "sites.squareCLIHelp"))
				}
				if err == nil {
					_, err = io.WriteString(stdout, commandText(stdout, "sites.copyShareCLIHelp"))
				}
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
		case "--state", "--config", "--peer", "--after", "--to", "--body", "--mode", "--cautious", "--invite", "--name", "--safety-number", "--format", "--confirm", "--duration", "--role", "--lighthouse", "--words", "--phone":
		default:
			return fail(2, i18n.Errorf("cli.unknownOptionUseHelp", key))
		}
		if _, duplicate := options[key]; duplicate {
			return fail(2, i18n.Errorf("cli.duplicateOption", key))
		}
		if !inline {
			if len(arguments) == 0 {
				return fail(2, i18n.Errorf("cli.needsAValue", key))
			}
			value = arguments[0]
			arguments = arguments[1:]
		}
		if strings.TrimSpace(value) == "" {
			return fail(2, i18n.Errorf("cli.mustNotBeEmpty", key))
		}
		options[key] = value
	}
	if len(positional) == 0 {
		_, _ = io.WriteString(stderr, commandText(stderr, "cli.areaHelp"))
		return 2
	}
	action := positional[0]
	if area == "sites" && (action == "share-copy" || action == "unshare-copy" || action == "shared-copies" || action == "remote-copies" || action == "keep-copy") {
		return copyDistributionCommand(positional, options, stdout, stderr)
	}
	if area == "sites" && strings.HasPrefix(action, "square-") {
		return squareSiteCommand(positional, options, stdout, stderr)
	}
	command := area + " " + action
	allowed := map[string]bool{"--state": true, "--config": true}
	wantArgs := 1
	switch command {
	case "messages files":
		return attachmentCommand(positional[1:], options, stdout, stderr)
	case "messages squares":
		return squareCommand(positional[1:], options, stdout, stderr)
	case "people spoken":
		return spokenCommand(positional[1:], options, stdout, stderr)
	case "network router":
		return routerCommand(positional[1:], options, stdout, stderr)
	case "network lighthouse":
		return lighthouseCommand(positional[1:], options, stdout, stderr)
	case "network drill":
		return drillCommand(positional[1:], options, stdout, stderr)
	case "network seeds":
		return seedCommand(positional[1:], options, stdout, stderr)
	case "sites add", "sites remove":
		wantArgs = 2
	case "sites logs", "sites restart", "sites open":
		wantArgs = 2
	case "sites share":
		wantArgs = 2
		allowed["--confirm"] = true
	case "sites unshare":
		wantArgs = 2
	case "sites remote-list":
		allowed["--peer"], allowed["--after"] = true, true
	case "sites remote-open", "sites open-copy", "sites keep", "sites discard-copy":
		wantArgs = 2
		allowed["--peer"] = true
	case "sites cancel-copy", "sites forget-copy":
		wantArgs = 2
	case "network paths":
		allowed["--mode"] = true
		allowed["--cautious"] = true
	case "messages list":
		allowed["--peer"] = true
	case "messages send":
		allowed["--to"], allowed["--body"] = true, true
	case "people accept":
		allowed["--invite"], allowed["--name"] = true, true
	case "people verify":
		allowed["--peer"], allowed["--safety-number"] = true, true
	case "people invite":
		allowed["--format"] = true
	case "sites list", "sites rescan", "sites shared", "sites copies", "people list", "people identity", "people phone-invite", "network status", "network reach":
	default:
		return fail(2, i18n.Errorf("cli.unknownCommandUseHelp", command))
	}
	if mode, changing := options["--mode"]; changing && mode != "automatic" && mode != "internet" && mode != "beacon" {
		return fail(2, i18n.Errorf("paths.chooseMode"))
	}
	if cautious, changing := options["--cautious"]; changing && (cautious != "on" && cautious != "off" || options["--mode"] != "") {
		return fail(2, i18n.Errorf("safety.cautiousCLIInvalid"))
	}
	if len(positional) != wantArgs {
		return fail(2, i18n.Errorf("cli.invalidArgumentsForUseHelp", command))
	}
	if command == "sites share" && options["--confirm"] != "peers" {
		return fail(2, i18n.Errorf("sites.peerConsent"))
	}
	if command == "sites logs" || command == "sites restart" || command == "sites open" || command == "sites share" || command == "sites unshare" || command == "sites remote-open" || command == "sites open-copy" || command == "sites keep" || command == "sites discard-copy" {
		slug := positional[1]
		if slug == "" || len(slug) > 512 || scanner.Slug(slug) != slug {
			return fail(2, i18n.Errorf("cli.chooseTheSiteSLowercaseURLSlugFromSites"))
		}
	}
	if command == "sites cancel-copy" && !canonicalDrillJobID(positional[1]) || command == "sites forget-copy" && !snapshot.ValidHash(positional[1]) {
		return fail(2, snapshot.ErrInvalid)
	}
	for key := range options {
		if !allowed[key] {
			return fail(2, i18n.Errorf("cli.isNotAnOptionFor", key, command))
		}
	}
	for _, key := range []string{"--peer", "--to"} {
		if ((command == "messages list" || command == "people verify" || command == "sites remote-list" || command == "sites remote-open" || command == "sites open-copy" || command == "sites keep" || command == "sites discard-copy") && key == "--peer") || (command == "messages send" && key == "--to") {
			decoded, err := hex.DecodeString(options[key])
			if err != nil || len(decoded) != 32 {
				return fail(2, i18n.Errorf("cli.requiresA64CharacterHexPublicKey", key))
			}
		}
	}
	if command == "people accept" && (options["--invite"] == "" || len(options["--invite"]) > invite.MaxQRText || len(options["--name"]) > 4*addressbook.MaxPetnameCharacters || utf8.RuneCountInString(options["--name"]) > addressbook.MaxPetnameCharacters) {
		return fail(2, i18n.Errorf("contacts.acceptUsage"))
	}
	if command == "people verify" && (options["--safety-number"] == "" || len(options["--safety-number"]) > 90) {
		return fail(2, i18n.Errorf("contacts.verifyUsage"))
	}
	if format, chosen := options["--format"]; chosen && format != "qr" && format != "sms" {
		return fail(2, i18n.Errorf("contacts.chooseFormat"))
	}
	if command == "messages send" && (strings.TrimSpace(options["--body"]) == "" || len(options["--body"]) > delivery.MaxBodyBytes || !utf8.ValidString(options["--body"])) {
		return fail(2, i18n.Errorf("cli.bodyRequiresNonblankUTF8TextOfAtMost4096Bytes"))
	}
	var result any
	var err error
	if command == "sites add" || command == "sites remove" {
		result, err = areaSiteReference(action, positional[1], options["--config"])
	} else {
		var api *localAPI
		api, err = newLocalAPI(options["--state"], commandLocale(stderr))
		if err == nil {
			// Keep every request at the persisted root, including CSRF acquisition.
			// Redirects must not turn a local command into an external request.
			expectedRootURL := api.baseURL
			api.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			requestTimeout := 5 * time.Second
			if command == "sites remote-open" {
				requestTimeout = 30 * time.Second
			}
			api.client.Timeout = requestTimeout
			defer api.client.CloseIdleConnections()
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			defer cancel()
			switch command {
			case "sites remote-list":
				var catalog peerhttp.Catalog
				err = api.postJSON(ctx, "/_beacon/api/sites/peers/catalog", map[string]string{"peer": options["--peer"], "after": options["--after"]}, &catalog)
				result = catalog
			case "sites remote-open", "sites open-copy":
				var site peerhttp.RemoteSite
				path := "/_beacon/api/sites/peers/open"
				if command == "sites open-copy" {
					path += "-copy"
				}
				if command == "sites remote-open" {
					var opened snapshot.OpenResult
					opened, err = api.openSiteResult(ctx, path, map[string]string{"peer": options["--peer"], "slug": positional[1]})
					if err == nil && opened.Job != nil {
						result = *opened.Job
						break
					}
					if err == nil && opened.Site != nil {
						site = *opened.Site
					}
				} else {
					err = api.postJSON(ctx, path, map[string]string{"peer": options["--peer"], "slug": positional[1]}, &site)
				}
				if err == nil {
					err = validatePeerLauncher(site, options["--peer"], positional[1])
				}
				if err == nil {
					if openURL == nil {
						err = i18n.Errorf("cli.theBrowserLauncherIsUnavailable")
					} else {
						err = openURL(site.LauncherURL)
					}
				}
				result = site
			case "sites copies":
				var state snapshot.KeptState
				err = api.get(ctx, "/_beacon/api/sites/peers/saved", &state)
				result = state
			case "sites keep":
				var job snapshot.KeepJob
				err = api.postJSONStatus(ctx, "/_beacon/api/sites/peers/keep", map[string]string{"peer": options["--peer"], "slug": positional[1]}, &job, http.StatusAccepted)
				if err == nil && (!canonicalDrillJobID(job.ID) || job.Peer != options["--peer"] || job.Slug != positional[1]) {
					err = snapshot.ErrInvalid
				}
				result = job
			case "sites cancel-copy", "sites forget-copy", "sites discard-copy":
				action := map[string]string{"sites cancel-copy": "cancel", "sites forget-copy": "forget", "sites discard-copy": "discard"}[command]
				payload := map[string]string{"id": positional[1]}
				if action == "discard" {
					payload = map[string]string{"peer": options["--peer"], "slug": positional[1]}
				}
				var accepted struct {
					ID string `json:"id"`
				}
				err = api.postJSONStatus(ctx, "/_beacon/api/sites/peers/"+action, payload, &accepted, http.StatusAccepted)
				if err == nil && action != "discard" && accepted.ID != positional[1] {
					err = snapshot.ErrInvalid
				}
				result = accepted
			case "sites shared":
				var raw json.RawMessage
				err = api.get(ctx, "/_beacon/api/sites/peers", &raw)
				result = raw
			case "sites share", "sites unshare":
				var raw json.RawMessage
				path := "/_beacon/api/sites/peers/stop"
				payload := map[string]any{"slug": positional[1]}
				if command == "sites share" {
					path = "/_beacon/api/sites/peers/share"
					payload["confirmed"] = true
				}
				err = api.postJSON(ctx, path, payload, &raw)
				result = raw
			case "people phone-invite":
				var raw json.RawMessage
				err = api.postJSON(ctx, "/_beacon/api/contacts/phone-invite", struct{}{}, &raw)
				result = raw
			case "people invite":
				var raw json.RawMessage
				path := "/_beacon/api/contacts/invite"
				if format := options["--format"]; format != "" {
					path += "?format=" + url.QueryEscape(format)
				}
				err = api.get(ctx, path, &raw)
				result = raw
			case "people accept":
				err = api.post(ctx, "/_beacon/api/contacts/accept", map[string]string{"invite": options["--invite"], "petname": options["--name"]})
				result = map[string]bool{"accepted": true}
			case "people verify":
				err = api.post(ctx, "/_beacon/api/contacts/verify", map[string]any{"public_key": options["--peer"], "safety_number": options["--safety-number"], "confirmed": true})
				result = map[string]any{"public_key": options["--peer"], "verified": true}
			case "network paths":
				if cautious, changing := options["--cautious"]; changing {
					enabled := cautious == "on"
					err = api.post(ctx, "/_beacon/api/safety/cautious", map[string]bool{"enabled": enabled})
					result = map[string]any{"requested_cautious": enabled, "saved": true}
				} else if mode, changing := options["--mode"]; changing {
					err = api.post(ctx, "/_beacon/api/network/paths", map[string]string{"mode": mode})
					result = map[string]any{"requested_mode": mode, "saved": true}
				} else {
					var raw json.RawMessage
					err = api.get(ctx, "/_beacon/api/network/paths", &raw)
					result = raw
				}
			case "sites logs":
				var snapshot supervisor.Snapshot
				err = api.get(ctx, "/_beacon/api/logs/"+positional[1], &snapshot)
				if err == nil && snapshot.Status == "" {
					err = i18n.Errorf("cli.theRunningBeaconServerDidNotProvideACommand")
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
						err = i18n.Errorf("cli.theBrowserLauncherIsUnavailable")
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
					err = i18n.Errorf("cli.theRunningBeaconServerDidNotProvideASecurity")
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
					"people identity": "/_beacon/api/people", "network status": "/_beacon/api/services", "network reach": "/_beacon/api/network/reach",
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
						err = i18n.Errorf("cli.peopleUnavailableNoCurrentDiscoverySnapshot")
					}
					if err == nil && action == "identity" {
						if len(snapshot.Identity) == 0 || string(snapshot.Identity) == "null" {
							err = i18n.Errorf("cli.localPublicIdentityUnavailable")
						}
						result = snapshot.Identity
					}
					if err == nil && action == "list" {
						var saved struct {
							Contacts json.RawMessage `json:"contacts"`
						}
						err = api.get(ctx, "/_beacon/api/contacts", &saved)
						if err == nil {
							var entries []json.RawMessage
							if json.Unmarshal(saved.Contacts, &entries) != nil || entries == nil {
								err = i18n.Errorf("contacts.errorUnavailable")
								break
							}
							var combined map[string]json.RawMessage
							err = json.Unmarshal(raw, &combined)
							if err == nil {
								combined["contacts"] = saved.Contacts
								result = combined
							}
						}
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
	invalid := i18n.Errorf("cli.theSiteDoesNotHaveAVerifiedReadyLocal")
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
		return nil, i18n.Errorf("cli.reachTheRunningBeaconServer", err)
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
		return nil, i18n.Errorf("cli.invalidOrOversizedMessageAcceptanceResponse")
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
			return nil, i18n.Errorf("cli.folderIsNotExplicitlyRegisteredAppsRootsDiscoveryIs", absolute)
		}
		configuration.Server.RegisteredApps = kept
		err = config.Save(configPath, configuration)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"action": action, "path": absolute, "changed": changed}, nil
}
