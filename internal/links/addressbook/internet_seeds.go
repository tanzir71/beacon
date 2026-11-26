package addressbook

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// InternetSeedRoute is an approved WSS source introduction, never a dial permit.
// The future transport must also enforce delivery policy and traffic budgets.
// Exported values are inspection copies; they cannot change sealed authority.
type InternetSeedRoute struct {
	URL       string
	ListKey   string
	Digest    string
	ExpiresAt int64
	url       string
	wire      []byte
	epoch     *seedEpoch
}

// canonicalInternetEndpoint performs no resolver or network I/O. URLs are public
// list data: credentials, query secrets, fragments and ambiguous paths are refused.
func canonicalInternetEndpoint(raw string) (string, bool) {
	if len(raw) == 0 || len(raw) > 2048 || strings.TrimSpace(raw) != raw || !strings.HasPrefix(raw, "wss://") || strings.Contains(raw, "#") {
		return "", false
	}
	for _, c := range raw {
		if c < 33 || c > 126 || c == '\\' {
			return "", false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "wss" || u.Opaque != "" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Is6() && !strings.HasPrefix(u.Host, "[") {
			return "", false
		}
		ip = ip.Unmap()
		if ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			return "", false
		}
		host = ip.Unmap().String()
	} else {
		if len(host) > 253 || !strings.Contains(host, ".") {
			return "", false
		}
		for _, label := range strings.Split(host, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return "", false
			}
			for _, c := range label {
				switch {
				case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-':
				default:
					return "", false
				}
			}
		}
	}
	port := u.Port()
	if port != "" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return "", false
		}
		port = strconv.Itoa(value)
		if port == "443" {
			port = ""
		}
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", false
	}
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
	if u.Path == "/" {
		u.Path = ""
	}
	if u.RawPath != "" || strings.Contains(raw, "%") || strings.Contains(u.Path, "//") || u.Path != "" && path.Clean(u.Path) != strings.TrimSuffix(u.Path, "/") {
		return "", false
	}
	return u.String(), true
}

// InternetSeedRoutes exposes only enabled, fully verified current endpoint
// introductions. Empty/legacy lists yield zero endpoints and perform zero I/O.
func (b *Book) InternetSeedRoutes(ctx context.Context, now time.Time) ([]InternetSeedRoute, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	stored, err := b.readSeedLists(ctx, b.db)
	if err != nil {
		return nil, err
	}
	var routes []InternetSeedRoute
	for _, seed := range stored {
		review, err := ReviewSeedBundle(seed.wire, now)
		if err != nil {
			return nil, ErrStore
		}
		if !seed.state.Enabled || !review.Valid {
			continue
		}
		epoch := b.seedEpochs[seed.key]
		if epoch == nil || epoch.ctx.Err() != nil {
			epoch = b.replaceSeedEpoch(seed.key, true)
		}
		for _, endpoint := range review.InternetEndpoints {
			routes = append(routes, InternetSeedRoute{URL: endpoint, ListKey: seed.key, Digest: review.Digest, ExpiresAt: review.ExpiresAt, url: endpoint, wire: bytes.Clone(seed.wire), epoch: epoch})
		}
	}
	slices.SortFunc(routes, func(a, b InternetSeedRoute) int {
		if c := strings.Compare(a.URL, b.URL); c != 0 {
			return c
		}
		return strings.Compare(a.ListKey, b.ListKey)
	})
	return routes, nil
}

// AuthorizeInternetSeedRoute rechecks exact signatures/URL/expiry/live approval
// without any I/O outside the local book. It grants source authority only, not
// policy, DNS, connection, destination-budget or retry admission. A transport must
// recheck it at actual I/O, including after waits, and honor the returned context.
func (b *Book) AuthorizeInternetSeedRoute(ctx context.Context, route InternetSeedRoute, now time.Time) (context.Context, context.CancelFunc, error) {
	return b.AuthorizeInternetSeedRouteFor(ctx, ctx, route, now)
}

// AuthorizeInternetSeedRouteFor keeps operation cancellation separate from the
// source lifetime. Both are owned contexts, never supplied by signed data.
func (b *Book) AuthorizeInternetSeedRouteFor(ctx, lifetime context.Context, route InternetSeedRoute, now time.Time) (context.Context, context.CancelFunc, error) {
	if err := lifetime.Err(); err != nil {
		return nil, nil, err
	}
	if route.epoch == nil || route.epoch.ctx.Err() != nil || route.URL != route.url {
		return nil, nil, ErrSeedApproval
	}
	_, review, err := decodeSeedBundle(route.wire, now)
	if err != nil || !review.Valid || review.Key != route.ListKey || review.Digest != route.Digest || review.ExpiresAt != route.ExpiresAt || !slices.Contains(review.InternetEndpoints, route.URL) {
		return nil, nil, ErrSeedApproval
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, nil, ErrClosed
	}
	if b.seedEpochs[route.ListKey] != route.epoch || route.epoch.ctx.Err() != nil {
		return nil, nil, ErrSeedApproval
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, storeError(err)
	}
	defer func() { _ = tx.Rollback() }()
	current, exists, err := b.loadSeed(ctx, tx, route.ListKey)
	if err != nil {
		return nil, nil, err
	}
	if !exists || !current.state.Enabled || current.review.Digest != route.Digest {
		return nil, nil, ErrSeedApproval
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, storeError(err)
	}
	lease, cancel := context.WithTimeout(lifetime, time.Unix(review.ExpiresAt, 0).Sub(now))
	stop := context.AfterFunc(route.epoch.ctx, cancel)
	return lease, func() { stop(); cancel() }, nil
}
