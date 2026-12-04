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
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	"github.com/tanzir71/beacon/internal/squares"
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
	scope  string
	public *squares.Copy
	access squares.Access
	active bool
	postID string
}

// Distributor is an inert, invocation-owned grant table, not a service. Keeping
// local bytes never creates a grant; Share requires separate session consent.
type Distributor struct {
	ctx       context.Context
	options   DistributionOptions
	mu        sync.Mutex
	grants    map[string]*copyGrant
	closed    bool
	wireBytes int64
}

func NewDistributor(ctx context.Context, options DistributionOptions) *Distributor {
	return &Distributor{ctx: ctx, options: options, grants: make(map[string]*copyGrant)}
}
func (d *Distributor) available(g *copyGrant) bool {
	return d.present(g) && g.active && (g.access == nil || g.access.Allowed())
}
func (d *Distributor) present(g *copyGrant) bool {
	return g != nil && g.ctx.Err() == nil && (g.access == nil || g.access.Context().Err() == nil) && (g.public == nil || g.public.ExpiresAt > time.Now().Unix()) && d.options.Has != nil && d.options.Has(g.offer.Signer, g.offer.Slug, g.offer.ID)
}
func copyKey(scope, id string) string {
	if scope == "" {
		return id
	}
	return scope + "/" + id
}
func (d *Distributor) drop(key string) {
	if g := d.grants[key]; g != nil {
		g.cancel()
		d.wireBytes -= int64(len(g.wire))
		delete(d.grants, key)
	}
}
func (d *Distributor) Share(ctx context.Context, id string, confirmed bool) (Offer, error) {
	g, err := d.stage(ctx, id, "", nil, confirmed)
	if err != nil {
		return Offer{}, err
	}
	return g.offer, nil
}
func (d *Distributor) stage(ctx context.Context, id, scope string, access squares.Access, confirmed bool) (*copyGrant, error) {
	if !confirmed {
		return nil, i18n.Errorf("sites.copyShareConsent")
	}
	if !ValidHash(id) || d.options.Copy == nil || scope != "" && (!squares.ValidScope(scope) || access == nil || access.Scope() != scope || !access.Allowed()) {
		return nil, ErrInvalid
	}
	proof, err := d.options.Copy(ctx, id)
	if err != nil {
		return nil, err
	}
	if proof.ID != id {
		return nil, ErrInvalid
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	offer := Offer{ID: id, Signer: proof.Signer, Slug: proof.Manifest.Slug, Name: proof.Manifest.Name, AsOf: proof.AsOf.Unix(), Bytes: proof.Total, Nonce: hex.EncodeToString(nonce[:])}
	if !offer.Valid() {
		return nil, ErrInvalid
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.ctx.Err() != nil || ctx.Err() != nil || d.options.Has == nil || !d.options.Has(proof.Signer, proof.Manifest.Slug, id) || access != nil && !access.Allowed() {
		return nil, ErrMissing
	}
	for key, g := range d.grants {
		if !d.present(g) {
			d.drop(key)
		}
	}
	key := copyKey(scope, id)
	var oldBytes int64
	if old := d.grants[key]; old != nil {
		oldBytes = int64(len(old.wire))
	}
	if d.grants[key] == nil && len(d.grants) >= policy.MaxPeers || d.wireBytes-oldBytes+int64(len(proof.Wire)) > MaxTotalBytes {
		return nil, ErrInvalid
	}
	d.drop(key)
	owned, cancel := context.WithCancel(d.ctx)
	g := &copyGrant{offer: offer, wire: proof.Wire, ctx: owned, cancel: cancel, scope: scope, access: access, active: scope == ""}
	if scope != "" {
		g.public = &squares.Copy{Domain: squares.CopyDomain, Scope: scope, ID: id, Signer: offer.Signer, Slug: offer.Slug, Name: offer.Name, AsOf: offer.AsOf, Bytes: offer.Bytes, Nonce: offer.Nonce, ExpiresAt: time.Now().Add(squares.Lifetime).Unix()}
		deadline, expire := context.WithDeadline(owned, time.Unix(g.public.ExpiresAt, 0))
		stop := context.AfterFunc(access.Context(), cancel)
		g.ctx = deadline
		g.cancel = func() { stop(); expire(); cancel() }
	}
	d.grants[key] = g
	d.wireBytes += int64(len(proof.Wire))
	return g, nil
}
func (d *Distributor) StageSquare(ctx context.Context, id, scope string, access squares.Access, confirmed bool) (squares.Copy, error) {
	if scope == "" {
		return squares.Copy{}, ErrInvalid
	}
	g, err := d.stage(ctx, id, scope, access, confirmed)
	if err != nil {
		return squares.Copy{}, err
	}
	return *g.public, nil
}
func (d *Distributor) ActivateSquare(ctx context.Context, c squares.Copy, postID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	g := d.grants[copyKey(c.Scope, c.ID)]
	if d.closed || ctx.Err() != nil || g == nil || g.public == nil || *g.public != c || !d.present(g) || !g.access.Allowed() || !ValidHash(postID) {
		return ErrMissing
	}
	g.active = true
	g.postID = postID
	return nil
}
func (d *Distributor) StopContact(id string) { d.mu.Lock(); defer d.mu.Unlock(); d.drop(id) }
func (d *Distributor) StopSquare(id, scope, nonce string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	key := copyKey(scope, id)
	if g := d.grants[key]; g != nil && (nonce == "" || g.offer.Nonce == nonce) {
		d.drop(key)
	}
}
func (d *Distributor) Squares() []squares.SharedCopy {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := []squares.SharedCopy{}
	for key, g := range d.grants {
		if !d.present(g) {
			d.drop(key)
			continue
		}
		if g.public != nil && g.active {
			result = append(result, squares.SharedCopy{Copy: *g.public, PostID: g.postID})
		}
	}
	slices.SortFunc(result, func(a, b squares.SharedCopy) int {
		return strings.Compare(copyKey(a.Scope, a.ID), copyKey(b.Scope, b.ID))
	})
	return result
}
func (d *Distributor) Stop(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for key, g := range d.grants {
		if g.offer.ID == id {
			d.drop(key)
		}
	}
}
func (d *Distributor) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	for key := range d.grants {
		d.drop(key)
	}
}
func (d *Distributor) List(after, exact string) Offers {
	return d.list(after, exact, peerhttp.CatalogPage)
}
func (d *Distributor) Local() Offers { return d.list("", "", policy.MaxPeers) }
func (d *Distributor) Find(signer, slug string) Offers {
	result := Offers{Copies: []Offer{}}
	for _, o := range d.Local().Copies {
		if o.Signer == signer && o.Slug == slug && (len(result.Copies) == 0 || o.AsOf > result.Copies[0].AsOf || o.AsOf == result.Copies[0].AsOf && o.ID > result.Copies[0].ID) {
			result.Copies = []Offer{o}
		}
	}
	return result
}
func (d *Distributor) list(after, exact string, limit int) Offers {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := Offers{Copies: []Offer{}}
	if d.closed || d.ctx.Err() != nil {
		return result
	}
	for id, g := range d.grants {
		if !d.present(g) {
			d.drop(id)
			continue
		}
		if g.scope != "" || !g.active {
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
		if err == nil && (query.Has("signer") || query.Has("slug")) {
			if len(query) != 2 || len(query["signer"]) != 1 || len(query["slug"]) != 1 || !ValidHash(query.Get("signer")) || !squares.ValidSlug(query.Get("slug")) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodHead {
				_ = json.NewEncoder(w).Encode(d.Find(query.Get("signer"), query.Get("slug")))
			}
			return
		}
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
	d.serveTransfer(w, r, grant, parts)
}
func (d *Distributor) ServeSquareHTTP(w http.ResponseWriter, r *http.Request) {
	scope, nonce, id, remainder, valid := squares.ParseCopyPath(r.URL.Path)
	if !valid || !peerhttp.ValidPath(r.URL.Path) || peerhttp.WorkerRequest(r.Header) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	d.mu.Lock()
	g := d.grants[copyKey(scope, id)]
	allowed := !d.closed && d.available(g) && g.public != nil && g.offer.Nonce == nonce
	d.mu.Unlock()
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	parts := []string{id, nonce}
	if remainder != "" {
		parts = append(parts, strings.Split(remainder, "/")...)
	}
	if len(parts) > 4 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	d.serveTransfer(w, r, g, parts)
}
func (d *Distributor) ServeFindSquareHTTP(w http.ResponseWriter, r *http.Request) {
	scope, signer, slug, valid := squares.ParseCopyFindPath(r.URL.Path)
	if !valid || !peerhttp.ValidPath(r.URL.Path) || r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var chosen *squares.SharedCopy
	for _, c := range d.Squares() {
		if c.Scope == scope && c.Signer == signer && c.Slug == slug && (chosen == nil || c.AsOf > chosen.AsOf || c.AsOf == chosen.AsOf && c.ID > chosen.ID) {
			copy := c
			chosen = &copy
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if chosen == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodHead {
		_ = json.NewEncoder(w).Encode(chosen)
	}
}
func FindSquareCopy(ctx context.Context, provider, scope, signer, slug string, roundTrip RoundTrip) (squares.SharedCopy, error) {
	if !squares.ValidPublic(provider) || !squares.ValidScope(scope) || !squares.ValidPublic(signer) || !squares.ValidSlug(slug) || roundTrip == nil {
		return squares.SharedCopy{}, ErrInvalid
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+provider+squares.CopyFindPath(scope, signer, slug), nil)
	if err != nil {
		return squares.SharedCopy{}, err
	}
	response, err := roundTrip(ctx, provider, request)
	if err != nil {
		return squares.SharedCopy{}, err
	}
	if response == nil || response.Body == nil {
		return squares.SharedCopy{}, ErrInvalid
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return squares.SharedCopy{}, ErrMissing
	}
	var c squares.SharedCopy
	decoder := json.NewDecoder(io.LimitReader(response.Body, int64(policy.PeerHTTP().ResponseBytes)+1))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil || decoder.Decode(new(any)) != io.EOF || !c.Valid() || !ValidHash(c.PostID) || c.Scope != scope || c.Signer != signer || c.Slug != slug || c.ExpiresAt <= time.Now().Unix() {
		return squares.SharedCopy{}, ErrInvalid
	}
	if _, err := SquareOffer(c.Copy); err != nil {
		return squares.SharedCopy{}, err
	}
	return c, nil
}
func (d *Distributor) serveTransfer(w http.ResponseWriter, r *http.Request, grant *copyGrant, parts []string) {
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
	if response, ok := w.(*peerhttp.Response); ok {
		if err := response.EnableFile(r.Context(), int64(len(data))); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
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
	result, err := readOffers(ctx, provider, path, roundTrip)
	if err != nil {
		return Offers{}, err
	}
	previous := after
	for _, offer := range result.Copies {
		if offer.ID <= previous || exact != "" && offer.ID != exact {
			return Offers{}, ErrInvalid
		}
		previous = offer.ID
	}
	if result.Next != "" && (len(result.Copies) != peerhttp.CatalogPage || result.Next != previous || exact != "") {
		return Offers{}, ErrInvalid
	}
	return result, nil
}
func FindOffers(ctx context.Context, provider, signer, slug string, roundTrip RoundTrip) (Offers, error) {
	if !ValidHash(provider) || !ValidHash(signer) || !squares.ValidSlug(slug) || roundTrip == nil {
		return Offers{}, ErrInvalid
	}
	result, err := readOffers(ctx, provider, CopiesPath+"?signer="+signer+"&slug="+url.QueryEscape(slug), roundTrip)
	if err != nil {
		return Offers{}, err
	}
	if len(result.Copies) > 1 || result.Next != "" {
		return Offers{}, ErrInvalid
	}
	for _, o := range result.Copies {
		if o.Signer != signer || o.Slug != slug {
			return Offers{}, ErrInvalid
		}
	}
	return result, nil
}
func readOffers(ctx context.Context, provider, path string, roundTrip RoundTrip) (Offers, error) {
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
	for _, offer := range result.Copies {
		if !offer.Valid() {
			return Offers{}, ErrInvalid
		}
	}
	return result, nil
}
