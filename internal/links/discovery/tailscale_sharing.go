package discovery

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// ProbeTailscaleServe reads the client's persisted Serve configuration and
// reports true only when its root handler targets this Beacon listener.
func ProbeTailscaleServe(ctx context.Context, mainPort int, probes TailscaleProbes) (bool, error) {
	probes = defaultTailscaleProbes(probes)
	binary := locateTailscale(probes)
	if binary == "" {
		return false, i18n.Errorf("discovery.errorTheTailscaleCLIIsNotInstalled")
	}
	output, err := probes.Run(ctx, binary, "serve", "status", "--json")
	if err != nil {
		return false, i18n.Errorf("discovery.errorReadTailscaleServeStatus", err)
	}
	var status struct {
		Web map[string]struct {
			Handlers map[string]struct {
				Proxy string `json:"Proxy"`
			} `json:"Handlers"`
		} `json:"Web"`
	}
	if err := json.Unmarshal(output, &status); err != nil {
		return false, i18n.Errorf("discovery.errorDecodeTailscaleServeStatus", err)
	}
	target := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(mainPort))
	for address, web := range status.Web {
		_, port, splitErr := net.SplitHostPort(address)
		if splitErr != nil || port != "443" {
			continue
		}
		root, found := web.Handlers["/"]
		if found && strings.TrimSuffix(root.Proxy, "/") == target {
			return true, nil
		}
	}
	return false, nil
}

// TailscaleFunnelExecutor returns the reversible per-app command boundary used
// by FunnelManager.
func TailscaleFunnelExecutor(mainPort int, probes TailscaleProbes) func(context.Context, FunnelAction) error {
	probes = defaultTailscaleProbes(probes)
	return func(ctx context.Context, action FunnelAction) error {
		if !validAppSlug(action.Slug) {
			return i18n.Errorf("discovery.errorInvalidAppSlug", action.Slug)
		}
		binary := locateTailscale(probes)
		if binary == "" {
			return i18n.Errorf("discovery.errorTheTailscaleCLIIsNotInstalled")
		}
		mount := "--set-path=/" + action.Slug
		arguments := []string{"funnel", "--https=443", mount}
		if action.Enable {
			target := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(mainPort)) + "/" + action.Slug + "/"
			arguments = []string{"funnel", "--bg", "--yes", "--https=443", mount, target}
		} else {
			arguments = append(arguments, "off")
		}
		return runTailscaleSharing(ctx, probes, binary, arguments)
	}
}

// SetTailscaleServe enables or disables tailnet-only HTTPS for all Beacon
// routes through the installed Tailscale client.
func SetTailscaleServe(ctx context.Context, mainPort int, enable bool, probes TailscaleProbes) error {
	probes = defaultTailscaleProbes(probes)
	binary := locateTailscale(probes)
	if binary == "" {
		return i18n.Errorf("discovery.errorTheTailscaleCLIIsNotInstalled")
	}
	arguments := []string{"serve", "--https=443", "off"}
	if enable {
		target := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(mainPort))
		arguments = []string{"serve", "--bg", "--yes", "--https=443", target}
	}
	return runTailscaleSharing(ctx, probes, binary, arguments)
}

func runTailscaleSharing(ctx context.Context, probes TailscaleProbes, binary string, arguments []string) error {
	output, err := probes.Run(ctx, binary, arguments...)
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		return i18n.Errorf("discovery.errorRunTailscale", arguments[0], err)
	}
	return i18n.Errorf("discovery.errorRunTailscaleWithOutput", arguments[0], err, detail)
}

func validAppSlug(slug string) bool {
	if slug == "" {
		return false
	}
	for _, character := range slug {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
			return false
		}
	}
	return true
}
