package dashboard

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/links/peerhttp"
	"github.com/tanzir71/beacon/internal/sites/snapshot"
	"github.com/tanzir71/beacon/internal/squares"
)

type SquareActions struct {
	OpenAvailable func(context.Context, string) (snapshot.OpenResult, error)
	Snapshot      func(context.Context, string) (events.SquareSnapshot, error)
	Join          func(context.Context, string, bool) error
	Leave         func(context.Context, string) error
	Post          func(context.Context, string, string) (squares.Post, error)
	Mute          func(context.Context, string, bool) error
	OpenSite      func(context.Context, string) (peerhttp.RemoteSite, error)
	KeepSite      func(context.Context, string) (snapshot.KeepJob, error)
}

func (h *handler) serveSquares(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/squares"
	if r.URL.Path == root && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		query, parseErr := url.ParseQuery(r.URL.RawQuery)
		if parseErr != nil || len(query) > 1 || len(query["scope"]) > 1 || len(query) == 1 && !query.Has("scope") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if h.squares.Snapshot == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		value, err := h.squares.Snapshot(r.Context(), query.Get("scope"))
		if err != nil {
			h.squareError(w, r, err)
			return
		}
		h.serveJSON(w, r, value)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var payload struct {
		Scope     string `json:"scope"`
		Body      string `json:"body"`
		Confirmed *bool  `json:"confirmed"`
		Author    string `json:"author"`
		Muted     *bool  `json:"muted"`
		ID        string `json:"id"`
	}
	var fields []string
	switch r.URL.Path {
	case root + "/open-site", root + "/keep-site":
		fields = []string{"id"}
	case root + "/join":
		fields = []string{"scope", "confirmed"}
	case root + "/leave":
		fields = []string{"scope"}
	case root + "/post":
		fields = []string{"scope", "body"}
	case root + "/mute":
		fields = []string{"author", "muted"}
	default:
		http.NotFound(w, r)
		return
	}
	if !h.decodeSeedMutation(w, r, &payload, fields) {
		return
	}
	var err error
	switch r.URL.Path {
	case root + "/keep-site":
		if h.squares.KeepSite == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var job snapshot.KeepJob
		job, err = h.squares.KeepSite(r.Context(), payload.ID)
		if err == nil {
			h.serveJSONStatus(w, r, job, http.StatusAccepted)
			return
		}
	case root + "/open-site":
		if h.squares.OpenAvailable != nil {
			var opened snapshot.OpenResult
			opened, err = h.squares.OpenAvailable(r.Context(), payload.ID)
			if err == nil {
				h.serveOpenResult(w, r, opened)
				return
			}
			break
		}
		if h.squares.OpenSite == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var value peerhttp.RemoteSite
		value, err = h.squares.OpenSite(r.Context(), payload.ID)
		if err == nil {
			h.serveJSON(w, r, value)
			return
		}
	case root + "/join":
		if h.squares.Join == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		err = h.squares.Join(r.Context(), payload.Scope, payload.Confirmed != nil && *payload.Confirmed)
	case root + "/leave":
		if h.squares.Leave == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		err = h.squares.Leave(r.Context(), payload.Scope)
	case root + "/mute":
		if h.squares.Mute == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if payload.Muted == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		err = h.squares.Mute(r.Context(), payload.Author, *payload.Muted)
	case root + "/post":
		if h.squares.Post == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var value squares.Post
		value, err = h.squares.Post(r.Context(), payload.Scope, payload.Body)
		if err == nil {
			h.serveJSONStatus(w, r, value, http.StatusAccepted)
			return
		}
	}
	if err != nil {
		h.squareError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) squareError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusServiceUnavailable
	if errors.Is(err, squares.ErrPost) || errors.Is(err, squares.ErrScope) || errors.Is(err, squares.ErrHop) {
		status = http.StatusBadRequest
	} else if errors.Is(err, events.ErrSquareConsent) {
		status = http.StatusForbidden
	} else if errors.Is(err, events.ErrSquareRate) || errors.Is(err, events.ErrBusy) {
		status = http.StatusTooManyRequests
	}
	http.Error(w, localizedDiagnostic(r, err), status)
}
