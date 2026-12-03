package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/shelf"
)

type bundleBrowserCapabilities struct {
	Available            bool `json:"available"`
	Messages             bool `json:"messages"`
	AddressBook          bool `json:"address_book"`
	HasJob               bool `json:"has_job"`
	MaxArchiveBytes      int  `json:"max_archive_bytes"`
	MaxChunkBytes        int  `json:"max_chunk_bytes"`
	MaxUploadChunkBytes  int  `json:"max_upload_chunk_bytes"`
	MinPassphraseRunes   int  `json:"min_passphrase_runes"`
	MaxPassphraseBytes   int  `json:"max_passphrase_bytes"`
	MaxShelfArchiveBytes int  `json:"max_shelf_archive_bytes"`
}

// Bind browser choices to configured owners and the same limits as CLI/jobs.
// This read performs no owner work or filesystem access and survives UI changes.
func (r *Runtime) bundleBrowserCapabilities() bundleBrowserCapabilities {
	facts := bundleBrowserCapabilities{
		MaxArchiveBytes: bundle.MaxArchiveBytes, MaxChunkBytes: MaxBundleChunkBytes,
		MaxUploadChunkBytes: MaxBundleUploadChunkBytes,
		MinPassphraseRunes:  bundle.MinPassphraseRunes, MaxPassphraseBytes: bundle.MaxPassphraseBytes,
		MaxShelfArchiveBytes: shelf.MaxArchiveBytes,
	}
	j := r.bundles
	if j == nil {
		return facts
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	facts.Messages, facts.AddressBook = j.options.Events != nil, j.options.Contacts != nil
	facts.HasJob = j.last.ID != ""
	facts.Available = j.ctx != nil && j.ctx.Err() == nil && !j.closing && j.options.Identity != nil && j.options.Identity.Signer() != nil
	return facts
}

func (r *Runtime) serveBundleRead(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		http.Error(response, i18n.Text(i18n.Select(request), "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if request.URL.Path == "/_beacon/api/bundle" {
		if request.URL.RawQuery != "" {
			http.Error(response, i18n.Text(i18n.Select(request), "bundle.jobChunkRange"), http.StatusBadRequest)
			return
		}
		writeBundleRead(response, request, r.bundleBrowserCapabilities())
		return
	}
	if request.URL.Path == "/_beacon/api/bundle/shelf" {
		if request.URL.RawQuery != "" {
			response.WriteHeader(http.StatusBadRequest)
			return
		}
		writeBundleRead(response, request, r.InstallerShelf())
		return
	}
	parts := strings.Split(strings.TrimPrefix(request.URL.Path, "/_beacon/api/bundle/jobs/"), "/")
	id := parts[0]
	current := id == "current" && len(parts) == 1
	decoded, err := hex.DecodeString(id)
	if !current && (err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != id) || len(parts) > 2 || len(parts) == 2 && parts[1] != "chunk" {
		http.NotFound(response, request)
		return
	}
	fail := func(err error, fallback int) {
		code := fallback
		if errors.Is(err, ErrBundleUnavailable) {
			code = http.StatusServiceUnavailable
		}
		if errors.Is(err, ErrBundleNotFound) {
			code = http.StatusNotFound
		}
		if errors.Is(err, ErrBundleBusy) {
			code = http.StatusConflict
		}
		http.Error(response, i18n.ErrorText(i18n.Select(request), err), code)
	}
	var result any
	if len(parts) == 1 {
		if request.URL.RawQuery != "" {
			fail(i18n.Errorf("bundle.jobChunkRange"), http.StatusBadRequest)
			return
		}
		var job BundleJobStatus
		var err error
		if current {
			job, err = r.CurrentBundleJob(request.Context())
		} else {
			job, err = r.BundleJob(request.Context(), id)
		}
		if err != nil {
			fail(err, http.StatusServiceUnavailable)
			return
		}
		result = struct {
			BundleJobStatus
			Error string `json:"error,omitempty"`
		}{job, job.Failure(i18n.Select(request))}
	} else {
		query, err := url.ParseQuery(request.URL.RawQuery)
		if err != nil || len(query) != 2 || len(query["offset"]) != 1 || len(query["size"]) != 1 {
			fail(i18n.Errorf("bundle.jobChunkRange"), http.StatusBadRequest)
			return
		}
		offset, offsetErr := strconv.ParseInt(query.Get("offset"), 10, 64)
		size, sizeErr := strconv.Atoi(query.Get("size"))
		if offsetErr != nil || sizeErr != nil || offset < 0 || size < 1 || size > MaxBundleChunkBytes {
			fail(i18n.Errorf("bundle.jobChunkRange"), http.StatusBadRequest)
			return
		}
		var chunk BundleChunk
		chunk, err = r.ReadBundle(request.Context(), id, offset, size)
		if err != nil {
			fail(err, http.StatusBadRequest)
			return
		}
		result = struct {
			Data  []byte `json:"data"`
			Total int64  `json:"total"`
		}{chunk.Data, chunk.Total}
	}
	writeBundleRead(response, request, result)
}

func writeBundleRead(response http.ResponseWriter, request *http.Request, result any) {
	response.Header().Set("Content-Type", "application/json")
	if request.Method == http.MethodHead {
		response.WriteHeader(http.StatusOK)
		return
	}
	_ = json.NewEncoder(response).Encode(result)
}
