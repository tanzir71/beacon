package discovery

import (
	"encoding/json"
	"net/netip"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// TailscaleStatus is the user-facing result of `tailscale status --json`.
type TailscaleStatus struct {
	BackendState string
	Host         string
	Message      string
	Copy         i18n.Copy
	ServeEnabled bool
}

// ParseTailscaleStatus extracts only the local node fields Beacon needs.
func ParseTailscaleStatus(data []byte) (TailscaleStatus, error) {
	var payload struct {
		BackendState string `json:"BackendState"`
		Self         struct {
			DNSName      string   `json:"DNSName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
		} `json:"Self"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return TailscaleStatus{}, i18n.Errorf("discovery.errorDecodeTailscaleStatus", err)
	}
	status := TailscaleStatus{BackendState: payload.BackendState}
	switch strings.ToLower(payload.BackendState) {
	case "running":
		status.Host = strings.TrimSuffix(strings.TrimSpace(payload.Self.DNSName), ".")
		if status.Host == "" {
			for _, candidate := range payload.Self.TailscaleIPs {
				if address, err := netip.ParseAddr(candidate); err == nil && !address.IsUnspecified() {
					status.Host = address.String()
					status = status.WithNotice("notice.tailscaleIPFallback")
					break
				}
			}
		}
		if status.Host == "" {
			status = status.WithNotice("notice.tailscaleNoAddress")
		}
	case "stopped":
		status = status.WithNotice("notice.tailscaleStopped")
	case "needslogin":
		status = status.WithNotice("notice.tailscaleLogin")
	default:
		status = status.WithNotice("notice.tailscaleNotReady")
	}
	return status, nil
}

// WithNotice retains owned explanation copy without changing verified state.
func (status TailscaleStatus) WithNotice(key string) TailscaleStatus {
	notice := i18n.NewNotice(key)
	status.Message, status.Copy = notice.Message, notice.Copy
	return status
}

// Localize renders owned explanation copy while keeping raw messages intact.
func (status TailscaleStatus) Localize(locale string) string {
	return status.Copy.Text(locale, status.Message)
}
