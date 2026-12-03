package addressbook

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// Resource sources are signed metadata only. They grant no DNS/socket/byte
// permission; the eventual downloader must use the shared policy owners.
const MaxResourceBytes int64 = policy.MaxResourceBodyBytes

// SeedResource binds an explicit download action to its purpose and artifact.
// Redirects enumerate exact alternate URLs, never an unrestricted host suffix.
type SeedResource struct {
	Purpose       string   `json:"purpose"`
	Name          string   `json:"name"`
	Version       string   `json:"version,omitempty"`
	OS            string   `json:"os,omitempty"`
	Arch          string   `json:"arch,omitempty"`
	URL           string   `json:"url"`
	SHA256        string   `json:"sha256,omitempty"`
	MaxBytes      int64    `json:"max_bytes"`
	ReleasePrefix string   `json:"release_prefix,omitempty"`
	Redirects     []string `json:"redirects,omitempty"`
}

func canonicalResourceURL(raw string) (string, bool) {
	if !strings.HasPrefix(raw, "https://") {
		return "", false
	}
	// Share the existing bounded public URL grammar: no credentials, query,
	// fragment, percent aliases, ambiguous paths or hidden resolver fallback.
	canonical, ok := canonicalInternetEndpoint("wss://" + strings.TrimPrefix(raw, "https://"))
	if !ok {
		return "", false
	}
	return "https://" + strings.TrimPrefix(canonical, "wss://"), true
}

func resourceComponent(value string) bool {
	if value == "" || value == "." || value == ".." || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func resourceSeedKey(resource SeedResource) string {
	return strings.Join([]string{resource.Purpose, resource.Name, resource.Version, resource.OS, resource.Arch}, "/")
}

func validSeedResource(resource SeedResource) bool {
	canonical, ok := canonicalResourceURL(resource.URL)
	if !ok || canonical != resource.URL || !resourceComponent(resource.Name) || resource.MaxBytes <= 0 || resource.MaxBytes > MaxResourceBytes || len(resource.Redirects) > 3 {
		return false
	}
	for i, destination := range resource.Redirects {
		canonical, ok := canonicalResourceURL(destination)
		if !ok || canonical != destination || destination == resource.URL || i > 0 && destination <= resource.Redirects[i-1] {
			return false
		}
	}
	switch resource.Purpose {
	case "runtime":
		digest, err := hex.DecodeString(resource.SHA256)
		return err == nil && len(digest) == 32 && hex.EncodeToString(digest) == resource.SHA256 && resourceComponent(resource.Version) && resourceComponent(resource.OS) && resourceComponent(resource.Arch) && resource.ReleasePrefix == ""
	case "updates":
		prefix, ok := canonicalResourceURL(resource.ReleasePrefix)
		if !ok || prefix != resource.ReleasePrefix || !strings.HasSuffix(prefix, "/") {
			return false
		}
		parsed, err := url.Parse(prefix)
		return err == nil && parsed.Path != "/" && parsed.Path != "" && resource.Name == "beacon" && resource.Version == "" && resource.OS == "" && resource.Arch == "" && resource.SHA256 == "" && resource.MaxBytes <= 64<<10
	default:
		return false
	}
}

func cloneSeedResource(resource SeedResource) SeedResource {
	resource.Redirects = slices.Clone(resource.Redirects)
	return resource
}

func sameSeedResource(a, b SeedResource) bool {
	first, err := json.Marshal(a)
	second, otherErr := json.Marshal(b)
	return err == nil && otherErr == nil && bytes.Equal(first, second)
}

// ResourceSeedRoute exposes inspection copies backed by sealed signed content
// and a revocable approval epoch. Editing any field cannot create authority.
type ResourceSeedRoute struct {
	Resource  SeedResource
	ListKey   string
	Digest    string
	ExpiresAt int64
	resource  SeedResource
	wire      []byte
	epoch     *seedEpoch
}

// ResourceSeedRoutes returns enabled, verified, unexpired explicit sources.
// Reading or approving them never starts a download or changes update settings.
func (b *Book) ResourceSeedRoutes(ctx context.Context, now time.Time) ([]ResourceSeedRoute, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil, ErrClosed
	}
	stored, err := b.readSeedLists(ctx, b.db)
	if err != nil {
		return nil, err
	}
	var routes []ResourceSeedRoute
	for _, seed := range stored {
		review, err := ReviewSeedBundle(seed.wire, now)
		if err != nil {
			return nil, ErrStore
		}
		if !seed.state.Enabled || !review.Valid || len(review.Resources) == 0 {
			continue
		}
		epoch := b.seedEpochs[seed.key]
		if epoch == nil || epoch.ctx.Err() != nil {
			epoch = b.replaceSeedEpoch(seed.key, true)
		}
		for _, resource := range review.Resources {
			routes = append(routes, ResourceSeedRoute{Resource: cloneSeedResource(resource), ListKey: seed.key, Digest: review.Digest, ExpiresAt: review.ExpiresAt, resource: cloneSeedResource(resource), wire: bytes.Clone(seed.wire), epoch: epoch})
		}
	}
	slices.SortFunc(routes, func(a, b ResourceSeedRoute) int {
		if compared := strings.Compare(resourceSeedKey(a.resource), resourceSeedKey(b.resource)); compared != 0 {
			return compared
		}
		return strings.Compare(a.ListKey, b.ListKey)
	})
	return routes, nil
}

// AuthorizeResourceSeedRoute rechecks exact purpose/artifact/URLs, SDK proofs,
// expiry and current local approval. The returned source lifetime must cancel
// every later policy/dial/body owner. This is not transport admission.
func (b *Book) AuthorizeResourceSeedRoute(ctx, lifetime context.Context, route ResourceSeedRoute, now time.Time) (context.Context, context.CancelFunc, error) {
	if err := lifetime.Err(); err != nil {
		return nil, nil, err
	}
	if route.epoch == nil || route.epoch.ctx.Err() != nil || !sameSeedResource(route.Resource, route.resource) {
		return nil, nil, ErrSeedApproval
	}
	_, review, err := decodeSeedBundle(route.wire, now)
	if err != nil || !review.Valid || review.Key != route.ListKey || review.Digest != route.Digest || review.ExpiresAt != route.ExpiresAt || !slices.ContainsFunc(review.Resources, func(resource SeedResource) bool { return sameSeedResource(resource, route.resource) }) {
		return nil, nil, ErrSeedApproval
	}
	return b.authorizeSeedReviewFor(ctx, lifetime, review, route.epoch, now)
}

func resourceDestination(resource SeedResource, destination string) bool {
	return destination == resource.URL || slices.Contains(resource.Redirects, destination)
}

// ResourceInternetRoute binds ONE exact resource URL to the existing shared
// DNS/destination/retry owners. Its HTTPS scheme cannot be used by the WSS client.
// No source, policy, socket, destination or byte reservation is created here.
func (b *Book) ResourceInternetRoute(ctx context.Context, route ResourceSeedRoute, destination string, now time.Time) (InternetSeedRoute, error) {
	lease, cancel, err := b.AuthorizeResourceSeedRoute(ctx, ctx, route, now)
	if err != nil {
		return InternetSeedRoute{}, err
	}
	defer cancel()
	if lease.Err() != nil || !resourceDestination(route.resource, destination) {
		return InternetSeedRoute{}, ErrSeedApproval
	}
	sealed := route
	sealed.Resource = cloneSeedResource(route.resource)
	sealed.resource = cloneSeedResource(route.resource)
	sealed.wire = bytes.Clone(route.wire)
	return InternetSeedRoute{URL: destination, ListKey: route.ListKey, Digest: route.Digest, ExpiresAt: route.ExpiresAt, url: destination, wire: bytes.Clone(route.wire), epoch: route.epoch, resource: &sealed}, nil
}
