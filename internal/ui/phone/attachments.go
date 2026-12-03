package phone

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/tanzir71/beacon/internal/events"
)

// FileStore is optional so a text-only embedding cannot accidentally grant
// desktop authority. Every method resolves the real phone credential itself.
type FileStore interface {
	AuthorizePhoneMutation(context.Context, string, string) (events.PhoneSession, error)
	PhoneAttachmentIO(context.Context, string, string) (*events.PhoneAttachmentLease, error)
	PhoneSendAttachments(context.Context, string, string, string, string, []events.Attachment) (events.Message, error)
	PhoneStageAttachment(context.Context, string, string, string, []byte) (events.Attachment, error)
	PhoneAttachmentStorage(context.Context, string) (events.AttachmentStorage, error)
	PhoneStartAttachmentFetch(context.Context, string, string, string, string) (events.AttachmentJob, error)
	PhoneCancelAttachmentFetch(context.Context, string, string, string) (events.AttachmentJob, error)
	PhoneOpenAttachment(context.Context, string, string, string, string) (*events.PhoneAttachmentRead, error)
	PhoneClearAttachments(context.Context, string, string) error
}

const fileRoot = Prefix + "api/files"

func fileEndpoint(path string) bool {
	switch path {
	case fileRoot, fileRoot + "/upload", fileRoot + "/fetch", fileRoot + "/cancel", fileRoot + "/download", fileRoot + "/clear":
		return true
	}
	return false
}

// Larger input/output time is granted only after current LAN/session/CSRF
// authentication. This preflight can deny; owned Store methods authorize again.
func (h *Handler) fileIOAllowed(r *http.Request) bool {
	if r.Method != http.MethodPost || r.URL.Path != fileRoot+"/upload" && r.URL.Path != fileRoot+"/download" || !h.options.Scope.Allows(r) || !sameOrigin(r) {
		return false
	}
	store, ok := h.options.Store.(FileStore)
	if !ok {
		return false
	}
	credential, err := phoneCookie(r)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	_, err = store.AuthorizePhoneMutation(ctx, credential, r.Header.Get("X-Beacon-Phone-CSRF"))
	return err == nil
}

func (h *Handler) serveAttachments(w http.ResponseWriter, r *http.Request) {
	store, ok := h.options.Store.(FileStore)
	if !ok {
		h.sessionError(w, r, events.ErrUnavailable)
		return
	}
	credential, err := phoneCookie(r)
	if err != nil {
		h.sessionError(w, r, err)
		return
	}
	if r.URL.Path == fileRoot {
		if !readMethod(w, r) {
			return
		}
		status, err := store.PhoneAttachmentStorage(r.Context(), credential)
		if err != nil {
			h.sessionError(w, r, err)
			return
		}
		h.json(w, r, status, http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	csrf := r.Header.Get("X-Beacon-Phone-CSRF")
	if !sameOrigin(r) {
		h.fail(w, r, events.ErrPhoneSession, http.StatusForbidden)
		return
	}
	if _, err := store.AuthorizePhoneMutation(r.Context(), credential, csrf); err != nil {
		h.sessionError(w, r, err)
		return
	}
	if r.URL.Path == fileRoot+"/upload" {
		names := r.URL.Query()["name"]
		if len(names) != 1 || len(r.URL.Query()) != 1 || len(names[0]) > 180 || r.ContentLength < 0 || r.ContentLength > events.MaxAttachmentBytes || r.Header.Get("Content-Type") != "application/octet-stream" {
			h.fail(w, r, events.ErrAttachment, http.StatusBadRequest)
			return
		}
		select {
		case h.fileIO <- struct{}{}:
			defer func() { <-h.fileIO }()
		default:
			h.sessionError(w, r, events.ErrBusy)
			return
		}
		lease, err := store.PhoneAttachmentIO(r.Context(), credential, csrf)
		if err != nil {
			h.sessionError(w, r, err)
			return
		}
		defer lease.Close()
		stopIO := phoneFileIO(w, r, lease.Context)
		defer stopIO()
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, events.MaxAttachmentBytes))
		if err != nil || int64(len(data)) != r.ContentLength {
			h.fail(w, r, events.ErrAttachment, http.StatusBadRequest)
			return
		}
		ref, err := store.PhoneStageAttachment(lease.Context, credential, csrf, names[0], data)
		if err != nil {
			h.sessionError(w, r, err)
			return
		}
		h.json(w, r, ref, http.StatusCreated)
		return
	}
	fields := []string{"message", "attachment"}
	if r.URL.Path == fileRoot+"/cancel" {
		fields = []string{"id"}
	}
	if r.URL.Path == fileRoot+"/clear" {
		fields = []string{"confirmed"}
	}
	var payload struct {
		Message    string `json:"message"`
		Attachment string `json:"attachment"`
		ID         string `json:"id"`
		Confirmed  bool   `json:"confirmed"`
	}
	if r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !h.mutation(w, r, &payload, fields) {
		return
	}
	if r.URL.Path == fileRoot+"/download" {
		select {
		case h.fileIO <- struct{}{}:
			defer func() { <-h.fileIO }()
		default:
			h.sessionError(w, r, events.ErrBusy)
			return
		}
		read, err := store.PhoneOpenAttachment(r.Context(), credential, csrf, payload.Message, payload.Attachment)
		if err != nil {
			h.sessionError(w, r, err)
			return
		}
		defer read.Close()
		if read.Context.Err() != nil {
			h.sessionError(w, r, events.ErrUnavailable)
			return
		}
		stopIO := phoneFileIO(w, r, read.Context)
		defer stopIO()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": read.File.Name}))
		w.Header().Set("Content-Length", strconv.Itoa(len(read.Data)))
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(read.Data)
		return
	}
	var job events.AttachmentJob
	switch r.URL.Path {
	case fileRoot + "/fetch":
		job, err = store.PhoneStartAttachmentFetch(r.Context(), credential, csrf, payload.Message, payload.Attachment)
	case fileRoot + "/cancel":
		job, err = store.PhoneCancelAttachmentFetch(r.Context(), credential, csrf, payload.ID)
	case fileRoot + "/clear":
		if !payload.Confirmed {
			h.fail(w, r, events.ErrAttachment, http.StatusBadRequest)
			return
		}
		err = store.PhoneClearAttachments(r.Context(), credential, csrf)
	}
	if err != nil {
		h.sessionError(w, r, err)
		return
	}
	if r.URL.Path == fileRoot+"/clear" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.json(w, r, job, http.StatusAccepted)
}

func phoneFileIO(w http.ResponseWriter, r *http.Request, lifetime context.Context) func() {
	controller := http.NewResponseController(w)
	finished := make(chan struct{})
	stop := context.AfterFunc(lifetime, func() {
		defer close(finished)
		if controller.SetReadDeadline(time.Now()) != nil && r.Body != nil {
			_ = r.Body.Close()
		}
		_ = controller.SetWriteDeadline(time.Now())
	})
	return func() {
		if !stop() {
			<-finished
		}
	}
}
