package gateway

import (
	"context"
	"html"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
)

func (e *entry) close() {
	e.once.Do(func() {
		e.mu.Lock()
		e.closing = true
		e.mu.Unlock()
		if e.stopScope != nil && e.stopScope() {
			e.watchDone()
		}
		if e.cancelScope != nil {
			e.cancelScope()
		}
		e.cancel()
		_ = e.server.Close()
		_ = e.listener.Close()
		e.users.Wait()
		<-e.done
	})
}

// DropSaved retires only this immutable copy's origin and joins its requests.
// A later copy cannot inherit pages or authority from an older origin.
func (m *Manager) DropSaved(id string) {
	m.mu.Lock()
	var retired []*entry
	for key, entry := range m.entries {
		if entry.SavedID == id {
			delete(m.entries, key)
			retired = append(retired, entry)
		}
	}
	m.mu.Unlock()
	for _, entry := range retired {
		entry.close()
	}
}

func (m *Manager) OpenSaved(ctx context.Context, peer, slug string) (peerhttp.RemoteSite, error) {
	if !validPeer(peer) || !validSlug(slug) {
		return peerhttp.RemoteSite{}, snapshot.ErrInvalid
	}
	ctx, release, err := m.begin(ctx)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	defer release()
	return m.openSaved(ctx, peer, slug)
}
func (m *Manager) openSaved(ctx context.Context, peer, slug string) (peerhttp.RemoteSite, error) {
	if m.options.Copy == nil || m.options.ReadCopy == nil {
		return peerhttp.RemoteSite{}, snapshot.ErrMissing
	}
	proof, err := m.options.Copy(ctx, peer, slug)
	if err != nil {
		return peerhttp.RemoteSite{}, err
	}
	if proof.Signer != peer || proof.Manifest.Slug != slug || !snapshot.ValidHash(proof.ID) || proof.AsOf.Unix() <= 0 {
		return peerhttp.RemoteSite{}, snapshot.ErrInvalid
	}
	provisional := &entry{RemoteSite: peerhttp.RemoteSite{Peer: peer, Site: peerhttp.Site{Slug: slug, Name: proof.Manifest.Name, Type: "static"}, Saved: true, SavedID: proof.ID, SavedAt: proof.AsOf.Unix()}, copy: &proof}
	return m.bind(ctx, provisional, key(peer, slug)+"/"+proof.ID, false)
}

func (m *Manager) serveSaved(w http.ResponseWriter, r *http.Request, e *entry) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, i18n.Text(i18n.Select(r), "sites.savedReadOnly"), http.StatusMethodNotAllowed)
		return
	}
	if !m.fact(e).Saved {
		http.Error(w, i18n.Text(i18n.Select(r), "sites.savedMissing"), http.StatusServiceUnavailable)
		return
	}
	proof := e.copy
	relative := strings.TrimPrefix(r.URL.Path, "/")
	manifest := proof.Manifest
	if relative == "" || strings.HasSuffix(relative, "/") {
		relative = path.Join(relative, manifest.Index)
	}
	index := slices.IndexFunc(manifest.Files, func(file snapshot.File) bool { return file.Path == relative })
	if index < 0 && manifest.SPA {
		index = slices.IndexFunc(manifest.Files, func(file snapshot.File) bool { return file.Path == manifest.Index })
	}
	if index < 0 {
		if manifest.DirectoryListing && (r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, "/")) {
			m.savedDirectory(w, r, e)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}
	file := manifest.Files[index]
	start, end := int64(0), file.Size
	partial := false
	if value := r.Header.Get("Range"); value != "" {
		if !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		left, right, ok := strings.Cut(strings.TrimPrefix(value, "bytes="), "-")
		if !ok {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if left == "" {
			suffix, err := strconv.ParseInt(right, 10, 64)
			if err != nil || suffix <= 0 {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			start = max(int64(0), file.Size-suffix)
		} else {
			var err error
			start, err = strconv.ParseInt(left, 10, 64)
			if err != nil {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			if right != "" {
				last, err := strconv.ParseInt(right, 10, 64)
				if err != nil || last < start || last >= file.Size {
					w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
					return
				}
				end = last + 1
			}
		}
		if start < 0 || start >= file.Size || end <= start {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		partial = true
	}
	if end-start > int64(policy.PeerHTTP().ResponseBytes) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	data := make([]byte, 0, int(end-start))
	for int64(len(data)) < end-start {
		size := int(min(int64(snapshot.ChunkBytes), end-start-int64(len(data))))
		chunk, err := m.options.ReadCopy(r.Context(), proof.ID, file.Path, start+int64(len(data)), size)
		if err != nil || len(chunk) == 0 || len(chunk) > size {
			http.Error(w, i18n.Text(i18n.Select(r), "sites.savedInvalid"), http.StatusServiceUnavailable)
			return
		}
		data = append(data, chunk...)
	}
	kind := mime.TypeByExtension(path.Ext(file.Path))
	if kind == "" {
		kind = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("ETag", `"`+proof.ID+"-"+file.BLAKE3+`"`)
	w.Header().Set("Last-Modified", proof.AsOf.UTC().Format(http.TimeFormat))
	w.Header().Set("X-Beacon-Saved-Copy", proof.ID)
	w.Header().Set("X-Beacon-Saved-As-Of", proof.AsOf.UTC().Format(http.TimeFormat))
	if partial {
		w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(end-1, 10)+"/"+strconv.FormatInt(file.Size, 10))
		w.WriteHeader(http.StatusPartialContent)
	}
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}
func (m *Manager) savedDirectory(w http.ResponseWriter, r *http.Request, e *entry) {
	prefix := strings.TrimPrefix(r.URL.Path, "/")
	seen := make(map[string]bool)
	var names []string
	for _, file := range e.copy.Manifest.Files {
		if rest, ok := strings.CutPrefix(file.Path, prefix); ok {
			first, _, nested := strings.Cut(rest, "/")
			if nested {
				first += "/"
			}
			if first != "" && !seen[first] {
				seen[first] = true
				names = append(names, first)
			}
		}
	}
	slices.Sort(names)
	var body strings.Builder
	body.WriteString("<!doctype html><meta charset=utf-8><meta name=viewport content=width=device-width,initial-scale=1><title>" + html.EscapeString(e.Name) + "</title><h1>" + html.EscapeString(e.Name) + "</h1><ul>")
	for _, name := range names {
		body.WriteString(`<li><a href="` + html.EscapeString((&url.URL{Path: "/" + prefix + name}).String()) + `">` + html.EscapeString(name) + "</a></li>")
	}
	body.WriteString("</ul>")
	if body.Len() > policy.PeerHTTP().ResponseBytes {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Beacon-Saved-Copy", e.SavedID)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body.String()))
	}
}
