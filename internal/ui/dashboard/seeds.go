package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// SeedActions binds private operator requests to the local Links store owner.
type SeedActions struct {
	List    func(context.Context, time.Time) ([]addressbook.SeedSummary, error)
	Import  func(context.Context, []byte, string, time.Time) (addressbook.SeedSummary, error)
	Enabled func(context.Context, string, bool, time.Time) (addressbook.SeedSummary, error)
	Export  func(context.Context, string) ([]byte, error)
	Sign    func(context.Context, []byte, bool, time.Time) ([]byte, error)
	Edit    func(context.Context, string, string, []string, time.Time) ([]byte, error)
	Replace func(context.Context, []byte, string, string, string, time.Time) (addressbook.SeedSummary, error)
}

func (dashboard *handler) serveSeeds(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	const root = "/_beacon/api/network/seeds"
	path := request.URL.Path
	actions := dashboard.seeds
	fail := func(err error) { http.Error(response, localizedDiagnostic(request, err), seedErrorStatus(err)) }
	unavailable := func() {
		http.Error(response, localizedMessage(request, "seeds.unavailable"), http.StatusServiceUnavailable)
	}
	if path == root || path == root+"/export" {
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			response.Header().Set("Allow", "GET, HEAD")
			http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
			return
		}
		if path == root {
			if actions.List == nil {
				unavailable()
				return
			}
			lists, err := actions.List(request.Context(), time.Now())
			if err != nil {
				fail(err)
				return
			}
			if lists == nil {
				lists = []addressbook.SeedSummary{}
			}
			dashboard.serveJSON(response, request, struct {
				Lists []addressbook.SeedSummary `json:"lists"`
			}{lists})
		} else {
			if actions.Export == nil {
				unavailable()
				return
			}
			wire, err := actions.Export(request.Context(), request.URL.Query().Get("key"))
			if err != nil {
				fail(err)
				return
			}
			dashboard.serveJSON(response, request, json.RawMessage(wire))
		}
		return
	}
	var fields []string
	switch path {
	case root + "/review", root + "/cosign":
		fields = []string{"bundle"}
	case root + "/import":
		fields = []string{"bundle", "digest", "confirmed", "replaces", "replaces_digest"}
	case root + "/edit":
		fields = []string{"key", "digest", "endpoints"}
	case root + "/enabled":
		fields = []string{"key", "enabled"}
	case root + "/sign":
		fields = []string{"manifest"}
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
		Bundle         json.RawMessage `json:"bundle"`
		Manifest       json.RawMessage `json:"manifest"`
		Digest         string          `json:"digest"`
		Confirmed      bool            `json:"confirmed"`
		Key            string          `json:"key"`
		Enabled        *bool           `json:"enabled"`
		Endpoints      []string        `json:"endpoints"`
		Replaces       string          `json:"replaces"`
		ReplacesDigest string          `json:"replaces_digest"`
	}
	if !dashboard.decodeSeedMutation(response, request, &payload, fields) {
		return
	}
	now := time.Now()
	switch path {
	case root + "/review":
		review, err := addressbook.ReviewSeedBundle(payload.Bundle, now)
		if err != nil {
			fail(err)
			return
		}
		dashboard.serveJSON(response, request, review)
	case root + "/import":
		if !payload.Confirmed {
			http.Error(response, localizedMessage(request, "seeds.confirmFirst"), http.StatusBadRequest)
			return
		}
		if (payload.Replaces == "") != (payload.ReplacesDigest == "") {
			fail(addressbook.ErrSeedApproval)
			return
		}
		if payload.Replaces != "" && actions.Replace == nil || payload.Replaces == "" && actions.Import == nil {
			unavailable()
			return
		}
		var saved addressbook.SeedSummary
		var err error
		if payload.Replaces != "" {
			saved, err = actions.Replace(request.Context(), payload.Bundle, payload.Digest, payload.Replaces, payload.ReplacesDigest, now)
		} else {
			saved, err = actions.Import(request.Context(), payload.Bundle, payload.Digest, now)
		}
		if err != nil {
			fail(err)
			return
		}
		dashboard.serveJSON(response, request, saved)
	case root + "/edit":
		if actions.Edit == nil {
			unavailable()
			return
		}
		wire, err := actions.Edit(request.Context(), payload.Key, payload.Digest, payload.Endpoints, now)
		if err != nil {
			fail(err)
			return
		}
		dashboard.serveJSON(response, request, json.RawMessage(wire))
	case root + "/enabled":
		if payload.Enabled == nil {
			fail(addressbook.ErrSeedApproval)
			return
		}
		if actions.Enabled == nil {
			unavailable()
			return
		}
		saved, err := actions.Enabled(request.Context(), payload.Key, *payload.Enabled, now)
		if err != nil {
			fail(err)
			return
		}
		dashboard.serveJSON(response, request, saved)
	case root + "/sign", root + "/cosign":
		if actions.Sign == nil {
			unavailable()
			return
		}
		input := payload.Manifest
		cosign := path == root+"/cosign"
		if cosign {
			input = payload.Bundle
		}
		wire, err := actions.Sign(request.Context(), input, cosign, now)
		if err != nil {
			fail(err)
			return
		}
		dashboard.serveJSON(response, request, json.RawMessage(wire))
	}
}

// The shared 40 KiB/CSRF/origin boundary applies before parsing. Seed envelopes
// also reject duplicate or case-alias approval fields; nested bundle/manifest
// objects are independently checked by the bounded address-book parser.
func (dashboard *handler) decodeSeedMutation(response http.ResponseWriter, request *http.Request, out any, fields []string) bool {
	var raw json.RawMessage
	if !dashboard.decodeMutation(response, request, &raw) {
		return false
	}
	valid := func() bool {
		d := json.NewDecoder(bytes.NewReader(raw))
		first, err := d.Token()
		if err != nil || first != json.Delim('{') {
			return false
		}
		allowed := make(map[string]bool, len(fields))
		for _, name := range fields {
			allowed[name] = true
		}
		seen := make(map[string]bool, len(fields))
		for d.More() {
			token, err := d.Token()
			name, ok := token.(string)
			if err != nil || !ok || !allowed[name] || seen[name] {
				return false
			}
			seen[name] = true
			var value json.RawMessage
			if d.Decode(&value) != nil {
				return false
			}
		}
		last, err := d.Token()
		return err == nil && last == json.Delim('}') && json.Unmarshal(raw, out) == nil
	}
	if !valid() {
		http.Error(response, localizedMessage(request, "uiSendOneJSONObjectWithinTheRequest"), http.StatusBadRequest)
		return false
	}
	return true
}

func seedErrorStatus(err error) int {
	if errors.Is(err, addressbook.ErrSeedFull) || errors.Is(err, addressbook.ErrSeedRollback) {
		return http.StatusConflict
	}
	for _, invalid := range []error{addressbook.ErrSeedBundle, addressbook.ErrSeedApproval} {
		if errors.Is(err, invalid) {
			return http.StatusBadRequest
		}
	}
	return http.StatusServiceUnavailable
}
