package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/discovery"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/launch"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/sites/supervisor"
)

const maximumCLIResponse = 4 << 20

type localAPI struct {
	baseURL  string
	client   *http.Client
	token    string
	operator string
}

func newLocalAPI(statePath string, languages ...string) (*localAPI, error) {
	if statePath == "" {
		var err error
		statePath, err = state.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	snapshot, err := state.Load(statePath)
	if err != nil {
		return nil, err
	}
	if snapshot.HTTPPort < 1 || snapshot.HTTPPort > 65535 {
		return nil, i18n.Errorf("cli.beaconIsNotRunningNoLocalHTTPPortIs")
	}
	api := localAPIForPort(snapshot.HTTPPort, languages...)
	ctx, cancel := context.WithTimeout(context.Background(), localOperatorTimeout)
	defer cancel()
	api.operator, err = loadOperatorCredential(ctx, statePath, snapshot.OperatorCredential)
	if err != nil {
		return nil, err
	}
	if api.operator != "" {
		parsed, parseErr := url.Parse(api.baseURL)
		if parseErr != nil {
			return nil, parseErr
		}
		api.client.Transport = operatorTransport{base: api.client.Transport, authority: parsed.Host, token: api.operator}
	}
	return api, nil
}

func localAPIForPort(port int, languages ...string) *localAPI {
	transport := &http.Transport{Proxy: nil}
	language := "en"
	if len(languages) > 0 {
		language = i18n.Language(languages[0])
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	return &localAPI{
		baseURL: baseURL,
		client:  &http.Client{Transport: commandLanguageTransport{base: transport, authority: strings.TrimPrefix(baseURL, "http://"), language: language}, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (api *localAPI) get(ctx context.Context, path string, result any) error {
	// #nosec G704 -- baseURL is fixed to validated loopback state and callers supply only Beacon-owned API paths.
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, api.baseURL+path, nil)
	if err != nil {
		return err
	}
	// #nosec G704 -- the transport has no proxy and the request authority is validated loopback state.
	response, err := api.client.Do(request)
	if err != nil {
		return i18n.Errorf("cli.reachTheRunningBeaconServer", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return responseError(response)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumCLIResponse+1))
	if err != nil {
		return i18n.Errorf("cli.readBeaconResponse", err)
	}
	if len(body) > maximumCLIResponse || !json.Valid(body) || bytes.Equal(bytes.TrimSpace(body), []byte("null")) {
		return i18n.Errorf("cli.invalidOrOversizedBeaconResponseExpectedOneJSONValue")
	}
	if err := json.Unmarshal(body, result); err != nil {
		return i18n.Errorf("cli.decodeBeaconResponse", err)
	}
	return nil
}

func (api *localAPI) post(ctx context.Context, path string, payload any) error {
	if api.token == "" {
		var status struct {
			CSRFToken string `json:"csrf_token"`
		}
		if err := api.get(ctx, "/_beacon/api/status", &status); err != nil {
			return err
		}
		if status.CSRFToken == "" {
			return i18n.Errorf("cli.theRunningBeaconServerDidNotProvideASecurity")
		}
		api.token = status.CSRFToken
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// #nosec G704 -- baseURL is fixed to validated loopback state and callers supply only Beacon-owned API paths.
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, api.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", api.baseURL)
	request.Header.Set("X-Beacon-CSRF", api.token)
	// #nosec G704 -- the transport has no proxy and the request authority is validated loopback state.
	response, err := api.client.Do(request)
	if err != nil {
		return i18n.Errorf("cli.reachTheRunningBeaconServer", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusNoContent {
		return responseError(response)
	}
	return nil
}

func (api *localAPI) health(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, api.baseURL+"/_beacon/healthz", nil)
	if err != nil {
		return err
	}
	response, err := api.client.Do(request)
	if err != nil {
		return i18n.Errorf("cli.reachTheRunningBeaconServer", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 16))
	if readErr != nil || response.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		return i18n.Errorf("cli.localHealthCheckReturnedHTTP", response.StatusCode)
	}
	return nil
}

func responseError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 16<<10))
	detail := strings.TrimSpace(string(body))
	if detail == "" {
		detail = response.Status
	}
	return i18n.Errorf("cli.beaconReturnedHTTP", response.StatusCode, detail)
}

func openCommand(arguments []string, _ io.Writer, stderr io.Writer) int {
	if len(arguments) != 0 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconOpen"))
		return 2
	}
	api, err := newLocalAPI("", commandLocale(stderr))
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotOpenTheDashboard", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := api.health(ctx); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotOpenTheDashboard", err)
		return 1
	}
	if err := launch.OpenURL(operatorAddress(api.baseURL+"/", api.operator)); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotOpenTheDashboard", err)
		return 1
	}
	return 0
}

type cliApp struct {
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	Port           int    `json:"port"`
	PrefersOwnPort bool   `json:"prefers_own_port"`
	URLs           struct {
		Path string `json:"path"`
		Own  string `json:"own"`
	} `json:"urls"`
}

func appsCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 0 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconApps"))
		return 2
	}
	api, err := newLocalAPI("", commandLocale(stderr))
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotListApps", err)
		return 1
	}
	var applications []cliApp
	if err := api.get(context.Background(), "/_beacon/api/apps", &applications); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotListApps", err)
		return 1
	}
	writer := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(writer, commandText(stderr, "cli.nameSLUGTYPESTATUSURL"))
	for _, application := range applications {
		address := api.baseURL + application.URLs.Path
		if application.URLs.Own != "" {
			address = application.URLs.Own
		}
		_, _ = fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n", application.Name, application.Slug, application.Type, application.Status, address)
	}
	if err := writer.Flush(); err != nil {
		return 1
	}
	return 0
}

func logsCommand(arguments []string, stdout, stderr io.Writer) int {
	follow := false
	var slug string
	for _, argument := range arguments {
		switch argument {
		case "-f", "--follow":
			follow = true
		default:
			if slug != "" {
				_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconLogsSlugF"))
				return 2
			}
			slug = argument
		}
	}
	if slug == "" {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconLogsSlugF"))
		return 2
	}
	api, err := newLocalAPI("", commandLocale(stderr))
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadLogs", slug, err)
		return 1
	}
	ctx := context.Background()
	previous := ""
	for {
		var snapshot supervisor.Snapshot
		if err := api.get(ctx, "/_beacon/api/logs/"+url.PathEscape(slug), &snapshot); err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadLogs", slug, err)
			return 1
		}
		addition := snapshot.Logs
		if strings.HasPrefix(snapshot.Logs, previous) {
			addition = strings.TrimPrefix(snapshot.Logs, previous)
		}
		if addition != "" {
			_, _ = io.WriteString(stdout, addition)
		}
		previous = snapshot.Logs
		if !follow {
			return 0
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func restartCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 1 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconRestartSlug"))
		return 2
	}
	api, err := newLocalAPI("", commandLocale(stderr))
	if err == nil {
		err = api.post(context.Background(), "/_beacon/api/apps/"+url.PathEscape(arguments[0])+"/restart", struct{}{})
	}
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotRestart", arguments[0], err)
		return 1
	}
	_, _ = commandPrintf(stdout, "cli.restarted", arguments[0])
	return 0
}

func tailscaleCommand(arguments []string, stdout, stderr io.Writer) int {
	return tailscaleCommandWithProbes(arguments, stdout, stderr, discovery.TailscaleProbes{})
}

func tailscaleCommandWithProbes(arguments []string, stdout, stderr io.Writer, probes discovery.TailscaleProbes) int {
	if len(arguments) == 0 || len(arguments) > 2 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconTailscaleStatusServeUnserveFunnelSlugUnfunnel"))
		return 2
	}
	action := arguments[0]
	if len(arguments) == 1 && action == "status" {
		status, err := discovery.ProbeTailscale(context.Background(), probes)
		if err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadTailscaleStatus", err)
			return 1
		}
		output := struct {
			State   string `json:"state"`
			Host    string `json:"host,omitempty"`
			Message string `json:"message,omitempty"`
		}{State: status.BackendState, Host: status.Host, Message: status.Localize(commandLocale(stdout))}
		if err := json.NewEncoder(stdout).Encode(output); err != nil {
			return 1
		}
		return 0
	}
	api, err := newLocalAPI("", commandLocale(stderr))
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotChangeTailscaleSharing", err)
		return 1
	}
	var path string
	var payload any
	switch action {
	case "serve", "unserve":
		if len(arguments) != 1 {
			_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconTailscaleServeUnserve"))
			return 2
		}
		path = "/_beacon/api/sharing/tailscale"
		payload = map[string]bool{"enabled": action == "serve"}
	case "funnel", "unfunnel":
		if len(arguments) != 2 || arguments[1] == "" {
			_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconTailscaleFunnelUnfunnelSlug"))
			return 2
		}
		path = "/_beacon/api/sharing/funnel/" + url.PathEscape(arguments[1])
		payload = map[string]any{"enabled": action == "funnel"}
		if action == "funnel" {
			payload.(map[string]any)["confirmation"] = arguments[1]
		}
	default:
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconTailscaleStatusServeUnserveFunnelSlugUnfunnel"))
		return 2
	}
	if err := api.post(context.Background(), path, payload); err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotChangeTailscaleSharing", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, commandText(stdout, "cli.tailscaleSharingUpdated"))
	return 0
}

func runtimeCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 2 || arguments[0] != "install" || !validRuntimeName(arguments[1]) {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconRuntimeInstallPhpMariadbPostgres"))
		return 2
	}
	api, err := newLocalAPI("", commandLocale(stderr))
	if err == nil {
		api.client.Timeout = 0
		installContext, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		err = api.post(installContext, "/_beacon/api/addons/"+arguments[1], map[string]string{"action": "install"})
		if err == nil {
			err = waitForRuntimeInstall(installContext, api, arguments[1])
		}
	}
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotInstall", arguments[1], err)
		return 1
	}
	_, _ = commandPrintf(stdout, "cli.installed", arguments[1])
	return 0
}

type cliAddonStatus struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Installed bool   `json:"installed"`
	Busy      bool   `json:"busy"`
	Message   string `json:"message"`
}

func waitForRuntimeInstall(ctx context.Context, api *localAPI, name string) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		var statuses []cliAddonStatus
		if err := api.get(ctx, "/_beacon/api/addons", &statuses); err != nil {
			return err
		}
		found := false
		for _, status := range statuses {
			if status.Name != name {
				continue
			}
			found = true
			if !status.Busy {
				if status.Message != "" {
					return errors.New(status.Message)
				}
				if status.Installed {
					return nil
				}
				return i18n.Errorf("cli.theInstallStoppedBeforeTheRuntimeWasRegistered", name)
			}
			break
		}
		if !found {
			return i18n.Errorf("cli.runtimeIsNotAvailableOnThisComputer", name)
		}
		select {
		case <-ctx.Done():
			return i18n.Errorf("cli.waitForInstallation", name, ctx.Err())
		case <-ticker.C:
		}
	}
}

func validRuntimeName(name string) bool {
	return name == "php" || name == "mariadb" || name == "postgres"
}

func configCommand(arguments []string, stdout, stderr io.Writer, injectedPath string) int {
	if len(arguments) != 1 {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconConfigPathValidateEdit"))
		return 2
	}
	configPath := injectedPath
	if configPath == "" {
		var err error
		configPath, err = config.DefaultPath()
		if err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotFindItsConfiguration", err)
			return 1
		}
	}
	switch arguments[0] {
	case "path":
		_, _ = fmt.Fprintln(stdout, configPath)
		return 0
	case "validate":
		if _, err := config.Load(configPath); err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconConfigurationIsInvalid", err)
			return 1
		}
		_, _ = commandPrintf(stdout, "cli.configurationIsValid", configPath)
		return 0
	case "edit":
		if _, err := os.Stat(configPath); errors.Is(err, os.ErrNotExist) {
			if err := config.Save(configPath, config.Default()); err != nil {
				_, _ = commandPrintf(stderr, "cli.beaconCouldNotCreateItsConfiguration", err)
				return 1
			}
		} else if err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotReadItsConfiguration", err)
			return 1
		}
		if err := launch.OpenPath(configPath); err != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotOpenItsConfiguration", err)
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconConfigPathValidateEdit"))
		return 2
	}
}

func firewallCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 1 || arguments[0] != "allow" {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.useBeaconFirewallAllow"))
		return 2
	}
	if runtime.GOOS != "windows" {
		_, _ = fmt.Fprintln(stderr, commandText(stderr, "cli.theFirewallCommandIsOnlyNeededOnWindows"))
		return 1
	}
	executable, err := os.Executable()
	if err != nil {
		_, _ = commandPrintf(stderr, "cli.beaconCouldNotLocateItsExecutable", err)
		return 1
	}
	desktop := filepath.Join(filepath.Dir(executable), "beacon.exe")
	if _, err := os.Stat(desktop); err != nil {
		desktop = executable
	}
	commands := [][]string{
		{"advfirewall", "firewall", "delete", "rule", "name=Beacon"},
		{"advfirewall", "firewall", "add", "rule", "name=Beacon", "dir=in", "action=allow", "program=" + desktop, "enable=yes", "profile=private"},
	}
	for _, arguments := range commands {
		commandContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		// #nosec G204 -- netsh is fixed and the executable path comes from os.Executable.
		output, commandErr := exec.CommandContext(commandContext, "netsh.exe", arguments...).CombinedOutput()
		cancel()
		if commandErr != nil {
			_, _ = commandPrintf(stderr, "cli.beaconCouldNotUpdateTheWindowsFirewallRuleRun", commandErr, strings.TrimSpace(string(output)))
			return 1
		}
	}
	_, _ = fmt.Fprintln(stdout, commandText(stdout, "cli.windowsNowAllowsBeaconOnPrivateNetworks"))
	return 0
}
