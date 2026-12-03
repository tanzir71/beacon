package dashboard

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/tanzir71/beacon/internal/events"
)

// AttachmentActions leave jobs, file authority and quotas with Events. The UI
// owns only bounded HTTP input/output and operator presentation.
type AttachmentActions struct {
	Stage       func(context.Context, string, []byte) (events.Attachment, error)
	Status      func(context.Context) (events.AttachmentStorage, error)
	Fetch       func(context.Context, string, string) (events.AttachmentJob, error)
	Cancel      func(context.Context, string) (events.AttachmentJob, error)
	Download    func(context.Context, string, string) (events.Attachment, []byte, error)
	Clear       func(context.Context) error
	ClearHosted func(context.Context, string) error
}

func (h *handler) serveAttachments(w http.ResponseWriter, r *http.Request) {
	const root = "/_beacon/api/attachments"
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(err error, status int) { http.Error(w, localizedDiagnostic(r, err), status) }
	if r.URL.Path == root {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if h.attachments.Status == nil {
			fail(events.ErrUnavailable, http.StatusServiceUnavailable)
			return
		}
		result, err := h.attachments.Status(r.Context())
		if err != nil {
			fail(err, http.StatusServiceUnavailable)
			return
		}
		h.serveJSON(w, r, result)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == root+"/upload" {
		if !h.authorizeMutation(w, r) {
			return
		}
		names := r.URL.Query()["name"]
		if h.attachments.Stage == nil || len(names) != 1 || len(r.URL.Query()) != 1 || len(names[0]) > 180 || r.ContentLength < 0 || r.ContentLength > events.MaxAttachmentBytes || r.Header.Get("Content-Type") != "application/octet-stream" {
			fail(events.ErrAttachment, http.StatusBadRequest)
			return
		}
		select {
		case h.attachmentIO <- struct{}{}:
			defer func() { <-h.attachmentIO }()
		default:
			fail(events.ErrBusy, http.StatusServiceUnavailable)
			return
		}
		controller := http.NewResponseController(w)
		_ = controller.SetReadDeadline(time.Now().Add(20 * time.Second))
		defer func() { _ = controller.SetReadDeadline(time.Time{}) }()
		r.Body = http.MaxBytesReader(w, r.Body, events.MaxAttachmentBytes)
		data, err := io.ReadAll(r.Body)
		if err != nil || int64(len(data)) != r.ContentLength {
			fail(events.ErrAttachment, http.StatusBadRequest)
			return
		}
		ref, err := h.attachments.Stage(r.Context(), names[0], data)
		if err != nil {
			fail(err, http.StatusServiceUnavailable)
			return
		}
		h.serveJSONStatus(w, r, ref, http.StatusCreated)
		return
	}
	var fields []string
	switch r.URL.Path {
	case root + "/fetch", root + "/download":
		fields = []string{"message", "attachment"}
	case root + "/cancel":
		fields = []string{"id"}
	case root + "/clear":
		fields = []string{"confirmed"}
	case root + "/clear-hosted":
		fields = []string{"confirmed", "public_key"}
	default:
		http.NotFound(w, r)
		return
	}
	var payload struct {
		Message    string `json:"message"`
		Attachment string `json:"attachment"`
		ID         string `json:"id"`
		Confirmed  bool   `json:"confirmed"`
		PublicKey  string `json:"public_key"`
	}
	if r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !h.decodeSeedMutation(w, r, &payload, fields) {
		return
	}
	if r.URL.Path == root+"/download" {
		if h.attachments.Download == nil {
			fail(events.ErrUnavailable, http.StatusServiceUnavailable)
			return
		}
		select {
		case h.attachmentIO <- struct{}{}:
			defer func() { <-h.attachmentIO }()
		default:
			fail(events.ErrBusy, http.StatusServiceUnavailable)
			return
		}
		ref, data, err := h.attachments.Download(r.Context(), payload.Message, payload.Attachment)
		if err != nil {
			fail(err, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Beacon-File-BLAKE3", ref.BLAKE3)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ref.Name}))
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		controller := http.NewResponseController(w)
		_ = controller.SetWriteDeadline(time.Now().Add(20 * time.Second))
		defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}
	var job events.AttachmentJob
	var err error
	switch r.URL.Path {
	case root + "/fetch":
		if h.attachments.Fetch == nil {
			err = events.ErrUnavailable
		} else {
			job, err = h.attachments.Fetch(r.Context(), payload.Message, payload.Attachment)
		}
	case root + "/cancel":
		if h.attachments.Cancel == nil {
			err = events.ErrUnavailable
		} else {
			job, err = h.attachments.Cancel(r.Context(), payload.ID)
		}
	case root + "/clear":
		if !payload.Confirmed {
			fail(events.ErrAttachment, http.StatusBadRequest)
			return
		}
		if h.attachments.Clear == nil {
			err = events.ErrUnavailable
		} else {
			err = h.attachments.Clear(r.Context())
		}
	case root + "/clear-hosted":
		if !payload.Confirmed {
			fail(events.ErrAttachment, http.StatusBadRequest)
			return
		}
		if h.attachments.ClearHosted == nil {
			err = events.ErrUnavailable
		} else {
			err = h.attachments.ClearHosted(r.Context(), payload.PublicKey)
		}
	}
	if err != nil {
		fail(err, http.StatusServiceUnavailable)
		return
	}
	if r.URL.Path == root+"/clear" || r.URL.Path == root+"/clear-hosted" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.serveJSONStatus(w, r, job, http.StatusAccepted)
}
