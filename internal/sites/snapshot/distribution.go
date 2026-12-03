package snapshot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

const CopiesPath = "/_beacon/copies"

// Offer identifies immutable publisher-signed bytes. The secured provider is
// supplied separately: a keeper never becomes the manifest's original signer.
type Offer struct {
	ID     string `json:"id"`
	Signer string `json:"signer"`
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	AsOf   int64  `json:"as_of"`
	Bytes  int64  `json:"bytes"`
	Nonce  string `json:"nonce"`
}

func (o Offer) Valid() bool {
	nonce, err := hex.DecodeString(o.Nonce)
	return ValidHash(o.ID) && ValidHash(o.Signer) && o.Slug != "" && len(o.Slug) <= 512 && scanner.Slug(o.Slug) == o.Slug && utf8.ValidString(o.Name) && utf8.RuneCountInString(o.Name) <= 120 && o.AsOf > 0 && o.Bytes >= 0 && o.Bytes <= MaxTotalBytes && err == nil && len(nonce) == 16 && hex.EncodeToString(nonce) == o.Nonce
}
func (o Offer) Path() string { return CopiesPath + "/" + o.ID + "/" + o.Nonce }

type Offers struct {
	Copies []Offer `json:"copies"`
	Next   string  `json:"next,omitempty"`
}

type DistributionOptions struct {
	Copy  func(context.Context, string) (Verified, error)
	Chunk func(context.Context, string, string) ([]byte, error)
	Has   func(string, string, string) bool
}
type copyGrant struct {
	offer  Offer
	wire   []byte
	ctx    context.Context
	cancel context.CancelFunc
}

// Distributor is an inert, invocation-owned grant table, not a service. Keeping
// local bytes never creates a grant; Share requires separate session consent.
type Distributor struct {
	ctx     context.Context
	options DistributionOptions
	mu      sync.Mutex
	grants  map[string]*copyGrant
	closed  bool
}

func NewDistributor(ctx context.Context, options DistributionOptions) *Distributor {
	return &Distributor{ctx: ctx, options: options, grants: make(map[string]*copyGrant)}
}
func (d *Distributor) available(g *copyGrant) bool {
	return g != nil && g.ctx.Err() == nil && d.options.Has != nil && d.options.Has(g.offer.Signer, g.offer.Slug, g.offer.ID)
}
func (d *Distributor) Share(ctx context.Context, id string, confirmed bool) (Offer, error) {
	if !confirmed {
		return Offer{}, i18n.Errorf("sites.copyShareConsent")
	}
	if !ValidHash(id) || d.options.Copy == nil {
		return Offer{}, ErrInvalid
	}
	proof, err := d.options.Copy(ctx, id)
	if err != nil {
		return Offer{}, err
	}
	if proof.ID != id {
		return Offer{}, ErrInvalid
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return Offer{}, err
	}
	offer := Offer{ID: id, Signer: proof.Signer, Slug: proof.Manifest.Slug, Name: proof.Manifest.Name, AsOf: proof.AsOf.Unix(), Bytes: proof.Total, Nonce: hex.EncodeToString(nonce[:])}
	if !offer.Valid() {
		return Offer{}, ErrInvalid
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.ctx.Err() != nil || ctx.Err() != nil || d.options.Has == nil || !d.options.Has(proof.Signer, proof.Manifest.Slug, id) {
		return Offer{}, ErrMissing
	}
	for key, g := range d.grants {
		if !d.available(g) {
			g.cancel()
			delete(d.grants, key)
		}
	}
	if d.grants[id] == nil && len(d.grants) >= policy.MaxPeers {
		return Offer{}, ErrInvalid
	}
	if old := d.grants[id]; old != nil {
		old.cancel()
	}
	owned, cancel := context.WithCancel(d.ctx)
	d.grants[id] = &copyGrant{offer: offer, wire: proof.Wire, ctx: owned, cancel: cancel}
	return offer, nil
}
func (d *Distributor) Stop(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if old := d.grants[id]; old != nil {
		old.cancel()
		delete(d.grants, id)
	}
}
func (d *Distributor) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	for id, g := range d.grants {
		g.cancel()
		delete(d.grants, id)
	}
}
func (d *Distributor) List(after, exact string) Offers {
	return d.list(after, exact, peerhttp.CatalogPage)
}
func (d *Distributor) Local() Offers { return d.list("", "", policy.MaxPeers) }
func (d *Distributor) list(after, exact string, limit int) Offers {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := Offers{Copies: []Offer{}}
	if d.closed || d.ctx.Err() != nil {
		return result
	}
	for id, g := range d.grants {
		if !d.available(g) {
			g.cancel()
			delete(d.grants, id)
			continue
		}
		if id > after && (exact == "" || id == exact) {
			result.Copies = append(result.Copies, g.offer)
		}
	}
	slices.SortFunc(result.Copies, func(a, b Offer) int { return strings.Compare(a.ID, b.ID) })
	if len(result.Copies) > limit {
		result.Copies = result.Copies[:limit]
		result.Next = result.Copies[len(result.Copies)-1].ID
	}
	return result
}
func (d *Distributor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == CopiesPath {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(query) > 1 || len(query) == 1 && (!query.Has("after") && !query.Has("id")) || query.Has("after") && len(query["after"]) != 1 || query.Has("id") && len(query["id"]) != 1 || query.Get("after") != "" && !ValidHash(query.Get("after")) || query.Has("id") && !ValidHash(query.Get("id")) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodHead {
			_ = json.NewEncoder(w).Encode(d.List(query.Get("after"), query.Get("id")))
		}
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, CopiesPath+"/"), "/")
	if !strings.HasPrefix(r.URL.Path, CopiesPath+"/") || !peerhttp.ValidPath(r.URL.Path) || len(parts) < 2 || len(parts) > 4 || !ValidHash(parts[0]) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	d.mu.Lock()
	grant := d.grants[parts[0]]
	allowed := !d.closed && d.available(grant) && grant.offer.Nonce == parts[1]
	d.mu.Unlock()
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if response, ok := w.(*peerhttp.Response); ok {
		response.Owner = grant.ctx
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(grant.ctx, cancel)
	defer func() { stop(); cancel() }()
	if ctx.Err() != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if len(parts) == 2 || len(parts) == 3 {
		method := http.MethodPost
		if len(parts) == 3 {
			method = http.MethodGet
			if parts[2] != grant.offer.Nonce {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		}
		if r.Method != method && (method != http.MethodGet || r.Method != http.MethodHead) {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.RawQuery != "" || r.ContentLength != 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		status := Publication{Job: grant.offer.Nonce, State: "ready", ID: grant.offer.ID, ManifestBytes: len(grant.wire), ContentBytes: grant.offer.Bytes}
		w.Header().Set("Content-Type", "application/json")
		if len(parts) == 2 {
			w.WriteHeader(http.StatusAccepted)
		}
		if r.Method != http.MethodHead {
			_ = json.NewEncoder(w).Encode(status)
		}
		return
	}
	if parts[2] != grant.offer.Nonce {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var data []byte
	switch parts[3] {
	case "manifest":
		if len(query) != 2 || len(query["offset"]) != 1 || len(query["size"]) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		offset, e1 := strconv.Atoi(query.Get("offset"))
		size, e2 := strconv.Atoi(query.Get("size"))
		if e1 != nil || e2 != nil || offset < 0 || offset >= len(grant.wire) || size < 1 || size > ChunkBytes {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data = grant.wire[offset:min(len(grant.wire), offset+size)]
		w.Header().Set("X-Beacon-Snapshot-ID", grant.offer.ID)
		w.Header().Set("X-Beacon-Snapshot-Bytes", strconv.Itoa(len(grant.wire)))
	case "chunk":
		if len(query) != 1 || len(query["hash"]) != 1 || !ValidHash(query.Get("hash")) || d.options.Chunk == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, err = d.options.Chunk(ctx, grant.offer.ID, query.Get("hash"))
		if err != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if ctx.Err() != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

// ReadOffers uses only the supplied admitted native transport. Listings are
// metadata, not verified copies, browser origins or authority to dial a host.
func ReadOffers(ctx context.Context, provider, after, exact string, roundTrip RoundTrip) (Offers, error) {
	if !ValidHash(provider) || after != "" && !ValidHash(after) || exact != "" && !ValidHash(exact) || after != "" && exact != "" || roundTrip == nil {
		return Offers{}, ErrInvalid
	}
	path := CopiesPath
	if after != "" {
		path += "?after=" + after
	} else if exact != "" {
		path += "?id=" + exact
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+provider+path, nil)
	if err != nil {
		return Offers{}, err
	}
	response, err := roundTrip(ctx, provider, request)
	if err != nil {
		return Offers{}, err
	}
	if response == nil || response.Body == nil {
		return Offers{}, ErrInvalid
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Offers{}, ErrMissing
	}
	var result Offers
	decoder := json.NewDecoder(io.LimitReader(response.Body, int64(policy.PeerHTTP().ResponseBytes)+1))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&result) != nil || decoder.Decode(new(any)) != io.EOF || len(result.Copies) > peerhttp.CatalogPage {
		return Offers{}, ErrInvalid
	}
	previous := after
	for _, offer := range result.Copies {
		if !offer.Valid() || offer.ID <= previous || exact != "" && offer.ID != exact {
			return Offers{}, ErrInvalid
		}
		previous = offer.ID
	}
	if result.Next != "" && (len(result.Copies) != peerhttp.CatalogPage || result.Next != previous || exact != "") {
		return Offers{}, ErrInvalid
	}
	return result, nil
}
