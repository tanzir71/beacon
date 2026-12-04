package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/links/policy"
	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/router"
	"github.com/tanzir71/beacon/internal/sites/scanner"
	savedsite "github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

type sitePublication struct {
	status  savedsite.Publication // peerMu protects status and capture
	capture *savedsite.Capture
}

func (s *Server) startSitePublication(grant *peerSiteGrant, mount router.Mount) (*sitePublication, error) {
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	if !grant.matches(mount) || s.peerClosed || s.options.SnapshotDirectory == "" || s.options.SnapshotIdentity == nil || mount.App.Kind != app.KindStatic {
		return nil, savedsite.ErrInvalid
	}
	if grant.publication != nil && grant.publication.status.State != "failed" {
		return grant.publication, nil
	}
	if s.snapshotJobs >= policy.MaxPeers || s.snapshotBytes >= savedsite.MaxTotalBytes {
		return nil, savedsite.ErrInvalid
	}
	select {
	case s.snapshotGate <- struct{}{}:
	default:
		return nil, savedsite.ErrInvalid
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		<-s.snapshotGate
		return nil, err
	}
	job := &sitePublication{status: savedsite.Publication{Job: hex.EncodeToString(token[:]), State: "running"}}
	s.activityMu.Lock()
	if s.closing {
		s.activityMu.Unlock()
		<-s.snapshotGate
		return nil, savedsite.ErrInvalid
	}
	s.activityWG.Add(1)
	s.activityMu.Unlock()
	grant.publication = job
	s.snapshotJobs++
	go s.runSitePublication(grant, job, mount.App)
	return job, nil
}

func (s *Server) runSitePublication(grant *peerSiteGrant, job *sitePublication, application app.App) {
	defer s.activityWG.Done()
	var captured *savedsite.Capture
	var accounted int64
	gateHeld := true
	defer func() {
		// Contain source/signing failures without exposing local paths or panic data.
		_ = recover()
		if err := captured.Close(); err != nil {
			s.reportFailure(i18n.Errorf("sites.savedCleanup"))
		}
		if gateHeld {
			<-s.snapshotGate
		}
		s.peerMu.Lock()
		s.snapshotJobs--
		s.snapshotBytes -= accounted
		job.capture = nil
		if job.status.State == "running" {
			job.status.State = "failed"
		}
		s.peerMu.Unlock()
	}()
	var err error
	captured, err = savedsite.Build(grant.ctx, s.options.SnapshotDirectory, s.options.SnapshotIdentity, application)
	s.peerMu.Lock()
	if err != nil || captured == nil || grant.ctx.Err() != nil || s.peerClosed || captured.Proof.Total+int64(len(captured.Proof.Wire))+s.snapshotBytes > savedsite.MaxTotalBytes {
		job.status.State = "failed"
		s.peerMu.Unlock()
		return
	}
	accounted = captured.Proof.Total + int64(len(captured.Proof.Wire))
	s.snapshotBytes += accounted
	job.capture = captured
	job.status.State = "ready"
	job.status.ID = captured.Proof.ID
	job.status.ManifestBytes = len(captured.Proof.Wire)
	job.status.ContentBytes = captured.Proof.Total
	s.peerMu.Unlock()
	<-s.snapshotGate
	gateHeld = false
	// Retain this immutable version only while its exact publication grant lives.
	<-grant.ctx.Done()
}

func (s *Server) peerSnapshotHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/_beacon/snapshots/"), "/")
	if len(parts) < 1 || len(parts) > 3 || parts[0] == "" || len(parts[0]) > 512 || scanner.Slug(parts[0]) != parts[0] {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	current := s.snapshot.Load()
	if current == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	mount, known := current.mounts[parts[0]]
	s.peerMu.Lock()
	grant := s.peerGrants[parts[0]]
	allowed := known && grant.matches(mount)
	s.peerMu.Unlock()
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	s.serveSnapshot(w, r, grant, mount, parts)
}

func (s *Server) squareSnapshotHTTP(w http.ResponseWriter, r *http.Request) {
	scope, nonce, slug, remainder, valid := squares.ParseSnapshotPath(r.URL.Path)
	if !valid || !peerhttp.ValidPath(r.URL.Path) || peerhttp.WorkerRequest(r.Header) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	current := s.snapshot.Load()
	if current == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	mount, known := current.mounts[slug]
	s.peerMu.Lock()
	grant := s.squareGrants[squareKey(scope, slug)]
	allowed := known && grant != nil && grant.active && grant.site.Nonce == nonce && grant.matches(mount)
	s.peerMu.Unlock()
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	parts := []string{slug}
	if remainder != "" {
		parts = append(parts, strings.Split(remainder, "/")...)
	}
	if len(parts) > 3 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.serveSnapshot(w, r, grant.peerSiteGrant, mount, parts)
}
func (s *Server) serveSnapshot(w http.ResponseWriter, r *http.Request, grant *peerSiteGrant, mount router.Mount, parts []string) {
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
	if len(parts) == 1 {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.RawQuery != "" || r.ContentLength != 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		job, err := s.startSitePublication(grant, mount)
		if err != nil {
			http.Error(w, i18n.Text(i18n.Select(r), "sites.savedUnavailable"), http.StatusServiceUnavailable)
			return
		}
		s.writePublicationStatus(w, r, job, http.StatusAccepted)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	decoded, err := hex.DecodeString(parts[1])
	if err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != parts[1] {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.peerMu.Lock()
	job := grant.publication
	if job == nil || job.status.Job != parts[1] {
		s.peerMu.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	captured := job.capture
	ready := job.status.State == "ready" && captured != nil
	s.peerMu.Unlock()
	if len(parts) == 2 {
		if r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.writePublicationStatus(w, r, job, http.StatusOK)
		return
	}
	if !ready {
		w.WriteHeader(http.StatusConflict)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var data []byte
	switch parts[2] {
	case "manifest":
		if len(query) != 2 || len(query["offset"]) != 1 || len(query["size"]) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		offset, e1 := strconv.Atoi(query.Get("offset"))
		size, e2 := strconv.Atoi(query.Get("size"))
		wire := captured.Proof.Wire
		if e1 != nil || e2 != nil || offset < 0 || offset >= len(wire) || size < 1 || size > savedsite.ChunkBytes {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data = wire[offset:min(len(wire), offset+size)]
		w.Header().Set("X-Beacon-Snapshot-ID", captured.Proof.ID)
		w.Header().Set("X-Beacon-Snapshot-Bytes", strconv.Itoa(len(wire)))
	case "chunk":
		if len(query) != 1 || len(query["hash"]) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, err = captured.Chunk(ctx, query.Get("hash"))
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
		// Preserve both the captured grant (previous Owner) and the request's
		// private/Square epoch through native framing and reader completion.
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

func (s *Server) writePublicationStatus(w http.ResponseWriter, r *http.Request, job *sitePublication, code int) {
	s.peerMu.Lock()
	status := job.status
	s.peerMu.Unlock()
	if status.State == "failed" {
		status.Error = i18n.Text(i18n.Select(r), "sites.savedFailed")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if r.Method != http.MethodHead {
		_ = json.NewEncoder(w).Encode(status)
	}
}
