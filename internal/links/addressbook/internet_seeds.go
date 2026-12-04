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

// InternetSeedRoute is an approved public source introduction, never a dial permit.
// Normal seed routes are WSS. A resource-only HTTPS route is created separately
// by ResourceInternetRoute and cannot enter the WSS client's protocol path.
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
	resource  *ResourceSeedRoute
}

// ApprovalCurrent inspects this issued route's original approval epoch without
// I/O. It observes disable/replacement synchronously, before an AfterFunc has
// propagated cancellation to a transport lease. This grants no dial, signature
// verification or destination permission; callers must still authorize the route.
func (route InternetSeedRoute) ApprovalCurrent(now time.Time) bool {
	return route.epoch != nil && route.epoch.ctx.Err() == nil && route.URL == route.url && now.Unix() < route.ExpiresAt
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
	review, err := verifiedInternetRoute(route, now)
	if err != nil {
		return nil, nil, ErrSeedApproval
	}
	return b.authorizeSeedReviewFor(ctx, lifetime, review, route.epoch, now)
}

func verifiedInternetRoute(route InternetSeedRoute, now time.Time) (SeedReview, error) {
	_, review, err := decodeSeedBundle(route.wire, now)
	if err != nil || !review.Valid || review.Key != route.ListKey || review.Digest != route.Digest || review.ExpiresAt != route.ExpiresAt || route.URL != route.url {
		return SeedReview{}, ErrSeedApproval
	}
	if route.resource == nil {
		if !slices.Contains(review.InternetEndpoints, route.URL) {
			return SeedReview{}, ErrSeedApproval
		}
	} else {
		resource := route.resource
		if resource.epoch != route.epoch || resource.ListKey != route.ListKey || resource.Digest != route.Digest || resource.ExpiresAt != route.ExpiresAt || !sameSeedResource(resource.Resource, resource.resource) || !resourceDestination(resource.resource, route.URL) || !slices.ContainsFunc(review.Resources, func(value SeedResource) bool { return sameSeedResource(value, resource.resource) }) {
			return SeedReview{}, ErrSeedApproval
		}
	}
	return review, nil
}
