package dashboard

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/tanzir71/beacon/internal/bundle"
	"github.com/tanzir71/beacon/internal/shelf"
)

// BundleActions admits application-owned jobs; the request does not own their
// worker lifetime. Private status/result reads stay with the application root.
type BundleActions struct {
	Export      func(context.Context, bool, bool, string, string) (string, error)
	Import      func(context.Context, string, string) (string, error)
	Cancel      func(context.Context, string) error
	Upload      func(context.Context, int64, string) (string, error)
	Append      func(context.Context, string, int64, []byte) (int64, error)
	ShelfPack   func(context.Context, string, string, string, string) (string, error)
	ShelfImport func(context.Context, string, string) (string, error)
	ShelfClear  func(context.Context) (string, error)
}

func (dashboard *handler) serveBundleMutation(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/bundle/"
	path := request.URL.Path
	var fields []string
	switch path {
	case root + "export":
		fields = []string{"messages", "address_book", "passphrase", "destination"}
	case root + "import":
		fields = []string{"archive_path", "passphrase"}
	case root + "cancel":
		fields = []string{"id"}
	case root + "upload":
		fields = []string{"size", "passphrase"}
	case root + "upload/chunk":
		fields = []string{"id", "offset", "data"}
	case root + "shelf-pack":
		fields = []string{"source", "checksums", "version", "destination"}
	case root + "shelf-import":
		fields = []string{"archive_path", "signer"}
	case root + "shelf-clear":
		fields = []string{}
	default:
		http.NotFound(response, request)
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "POST")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		Messages    bool   `json:"messages"`
		AddressBook bool   `json:"address_book"`
		Passphrase  string `json:"passphrase"`
		ArchivePath string `json:"archive_path"`
		ID          string `json:"id"`
		Destination string `json:"destination"`
		Size        int64  `json:"size"`
		Offset      int64  `json:"offset"`
		Data        []byte `json:"data"`
		Source      string `json:"source"`
		Checksums   string `json:"checksums"`
		Version     string `json:"version"`
		Signer      string `json:"signer"`
	}
	if !dashboard.decodeSeedMutation(response, request, &payload, fields) {
		return
	}
	fail := func(err error, code int) { http.Error(response, localizedDiagnostic(request, err), code) }
	unavailable := func() { fail(bundle.ErrJobUnavailable, http.StatusServiceUnavailable) }
	if path != root+"cancel" && path != root+"upload/chunk" && path != root+"shelf-pack" && path != root+"shelf-import" && path != root+"shelf-clear" {
		if err := bundle.ValidatePassphrase(payload.Passphrase); err != nil {
			fail(err, http.StatusBadRequest)
			return
		}
	}
	var id string
	var offset int64
	var err error
	switch path {
	case root + "shelf-clear":
		if dashboard.bundles.ShelfClear == nil {
			unavailable()
			return
		}
		id, err = dashboard.bundles.ShelfClear(request.Context())
	case root + "shelf-pack":
		if dashboard.bundles.ShelfPack == nil {
			unavailable()
			return
		}
		if !filepath.IsAbs(payload.Source) || !filepath.IsAbs(payload.Destination) || len(payload.Source) > 4096 || len(payload.Destination) > 4096 || len(payload.Checksums) > 255 || len(payload.Version) > 64 {
			fail(shelf.ErrInvalid, http.StatusBadRequest)
			return
		}
		id, err = dashboard.bundles.ShelfPack(request.Context(), payload.Source, payload.Checksums, payload.Version, payload.Destination)
	case root + "shelf-import":
		if dashboard.bundles.ShelfImport == nil {
			unavailable()
			return
		}
		if !filepath.IsAbs(payload.ArchivePath) || len(payload.ArchivePath) > 4096 || !shelf.ValidHash(payload.Signer) {
			fail(shelf.ErrInvalid, http.StatusBadRequest)
			return
		}
		id, err = dashboard.bundles.ShelfImport(request.Context(), payload.ArchivePath, payload.Signer)
	case root + "upload":
		if payload.Size < 1 || payload.Size > bundle.MaxArchiveBytes {
			fail(bundle.ErrJobChunkRange, http.StatusBadRequest)
			return
		}
		if dashboard.bundles.Upload == nil {
			unavailable()
			return
		}
		id, err = dashboard.bundles.Upload(request.Context(), payload.Size, payload.Passphrase)
	case root + "upload/chunk":
		if payload.Offset < 0 || len(payload.Data) < 1 || len(payload.Data) > bundle.MaxUploadChunkBytes {
			fail(bundle.ErrJobChunkRange, http.StatusBadRequest)
			return
		}
		decoded, decodeErr := hex.DecodeString(payload.ID)
		if decodeErr != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != payload.ID {
			fail(bundle.ErrJobNotFound, http.StatusNotFound)
			return
		}
		if dashboard.bundles.Append == nil {
			unavailable()
			return
		}
		id = payload.ID
		offset, err = dashboard.bundles.Append(request.Context(), id, payload.Offset, payload.Data)
	case root + "export":
		if payload.Destination != "" && (!filepath.IsAbs(payload.Destination) || len(payload.Destination) > 4096) {
			fail(bundle.ErrJobDestination, http.StatusBadRequest)
			return
		}
		if !payload.Messages && !payload.AddressBook {
			fail(bundle.ErrJobSelection, http.StatusBadRequest)
			return
		}
		if dashboard.bundles.Export == nil {
			unavailable()
			return
		}
		id, err = dashboard.bundles.Export(request.Context(), payload.Messages, payload.AddressBook, payload.Passphrase, payload.Destination)
	case root + "import":
		if !filepath.IsAbs(payload.ArchivePath) || len(payload.ArchivePath) > 4096 {
			fail(bundle.ErrJobArchivePath, http.StatusBadRequest)
			return
		}
		if dashboard.bundles.Import == nil {
			unavailable()
			return
		}
		id, err = dashboard.bundles.Import(request.Context(), payload.ArchivePath, payload.Passphrase)
	case root + "cancel":
		decoded, decodeErr := hex.DecodeString(payload.ID)
		if decodeErr != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != payload.ID {
			fail(bundle.ErrJobNotFound, http.StatusNotFound)
			return
		}
		if dashboard.bundles.Cancel == nil {
			unavailable()
			return
		}
		id, err = payload.ID, dashboard.bundles.Cancel(request.Context(), payload.ID)
	}
	if err != nil {
		code := http.StatusServiceUnavailable
		if errors.Is(err, bundle.ErrJobBusy) {
			code = http.StatusConflict
		}
		if errors.Is(err, bundle.ErrJobNotFound) {
			code = http.StatusNotFound
		}
		if errors.Is(err, bundle.ErrJobDestination) || errors.Is(err, bundle.ErrJobChunkRange) {
			code = http.StatusBadRequest
		}
		fail(err, code)
		return
	}
	dashboard.serveJSONStatus(response, request, struct {
		ID     string `json:"id"`
		Offset int64  `json:"offset,omitempty"`
	}{id, offset}, http.StatusAccepted)
}
