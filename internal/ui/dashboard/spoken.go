package dashboard

import (
	"encoding/hex"
	"net/http"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// All paths inherit the private operator boundary from serveContacts. Starting
// a network exchange additionally requires the existing origin/CSRF mutation
// guard, even though QR/SMS generation remains a local read.
func (dashboard *handler) serveSpoken(response http.ResponseWriter, request *http.Request) {
	actions := dashboard.contacts
	path := request.URL.Path
	if path == "/_beacon/api/contacts/spoken" {
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			response.Header().Set("Allow", "GET, HEAD")
			http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
			return
		}
		if actions.SpokenTargets == nil {
			http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
			return
		}
		targets, err := actions.SpokenTargets(request.Context())
		if err != nil {
			http.Error(response, localizedDiagnostic(request, err), http.StatusServiceUnavailable)
			return
		}
		if targets == nil {
			targets = []string{}
		}
		dashboard.serveJSON(response, request, struct {
			Lighthouses []string `json:"lighthouses"`
		}{targets})
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "POST")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if path == "/_beacon/api/contacts/spoken/cancel" {
		var payload struct{}
		if !dashboard.decodeSeedMutation(response, request, &payload, nil) {
			return
		}
		if actions.SpokenCancel == nil {
			http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
			return
		}
		if err := actions.SpokenCancel(request.Context()); err != nil {
			http.Error(response, localizedDiagnostic(request, err), contactErrorStatus(err))
			return
		}
		response.WriteHeader(http.StatusNoContent)
		return
	}
	var public, words, name string
	if path == "/_beacon/api/contacts/spoken/offer" {
		var payload struct {
			Lighthouse string `json:"lighthouse"`
		}
		if !dashboard.decodeSeedMutation(response, request, &payload, []string{"lighthouse"}) {
			return
		}
		public = payload.Lighthouse
	} else {
		var payload struct {
			Lighthouse string `json:"lighthouse"`
			Words      string `json:"words"`
			Petname    string `json:"petname"`
		}
		if !dashboard.decodeSeedMutation(response, request, &payload, []string{"lighthouse", "words", "petname"}) {
			return
		}
		public, words, name = payload.Lighthouse, payload.Words, payload.Petname
		if _, err := invite.NormalizeWords(words); err != nil || len(name) > 4*addressbook.MaxPetnameCharacters || !utf8.ValidString(name) || utf8.RuneCountInString(name) > addressbook.MaxPetnameCharacters {
			http.Error(response, localizedMessage(request, "contacts.spokenError"), http.StatusBadRequest)
			return
		}
	}
	key, err := hex.DecodeString(public)
	if err != nil || len(key) != 32 || hex.EncodeToString(key) != public {
		http.Error(response, localizedMessage(request, "contacts.spokenError"), http.StatusBadRequest)
		return
	}
	if path == "/_beacon/api/contacts/spoken/offer" && actions.SpokenOffer != nil {
		offer, err := actions.SpokenOffer(request.Context(), public)
		if err != nil {
			http.Error(response, localizedDiagnostic(request, err), contactErrorStatus(err))
			return
		}
		dashboard.serveJSON(response, request, offer)
		return
	}
	if path == "/_beacon/api/contacts/spoken/join" && actions.SpokenJoin != nil {
		if err := actions.SpokenJoin(request.Context(), public, words, name); err != nil {
			http.Error(response, localizedDiagnostic(request, err), contactErrorStatus(err))
			return
		}
		response.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
}
