package dashboard

import (
	"context"
	"errors"
	"net/http"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// Contact is private local acceptance and verification evidence. Reachable is
// supplied separately by an authenticated current transport, never by an invite.
type Contact struct {
	PublicKey     string `json:"public_key"`
	PeerID        string `json:"peer_id"`
	Name          string `json:"name"`
	Verified      bool   `json:"verified"`
	VerifiedAt    int64  `json:"verified_at"`
	ExpiresAt     int64  `json:"expires_at"`
	RecordExpired bool   `json:"record_expired"`
	SafetyNumber  string `json:"safety_number"`
	Reachable     bool   `json:"reachable"`
}

// ContactActions binds the local private API to the Links contact-store owner.
type ContactActions struct {
	List          func(context.Context) ([]Contact, error)
	Invite        func(context.Context) (invite.Invitation, error)
	SMSInvite     func(context.Context) (invite.Invitation, error)
	PhoneInvite   func(context.Context) (invite.Invitation, error)
	Phones        func(context.Context) ([]events.PhoneGuest, error)
	SpokenTargets func(context.Context) ([]string, error)
	SpokenOffer   func(context.Context, string) (invite.Invitation, error)
	SpokenJoin    func(context.Context, string, string, string) error
	SpokenCancel  func(context.Context) error
	Accept        func(context.Context, string, string) error
	Confirm       func(context.Context, string, string) error
}

func (dashboard *handler) serveContacts(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	path := request.URL.Path
	actions := dashboard.contacts
	if path == "/_beacon/api/contacts/phones" {
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			response.Header().Set("Allow", "GET, HEAD")
			response.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		phones := []events.PhoneGuest{}
		if actions.Phones != nil {
			var err error
			phones, err = actions.Phones(request.Context())
			if err != nil {
				http.Error(response, localizedDiagnostic(request, err), http.StatusServiceUnavailable)
				return
			}
		}
		dashboard.serveJSON(response, request, struct {
			Phones []events.PhoneGuest `json:"phones"`
		}{phones})
		return
	}
	if path == "/_beacon/api/contacts/phone-invite" {
		if request.Method != http.MethodPost {
			response.Header().Set("Allow", "POST")
			response.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var payload struct{}
		if !dashboard.decodeSeedMutation(response, request, &payload, nil) {
			return
		}
		if actions.PhoneInvite == nil {
			http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
			return
		}
		invitation, err := actions.PhoneInvite(request.Context())
		if err != nil {
			http.Error(response, localizedDiagnostic(request, err), contactErrorStatus(err))
			return
		}
		dashboard.serveJSON(response, request, invitation)
		return
	}
	if path == "/_beacon/api/contacts/spoken" || path == "/_beacon/api/contacts/spoken/offer" || path == "/_beacon/api/contacts/spoken/join" || path == "/_beacon/api/contacts/spoken/cancel" {
		dashboard.serveSpoken(response, request)
		return
	}
	if path == "/_beacon/api/contacts" || path == "/_beacon/api/contacts/invite" {
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			response.Header().Set("Allow", "GET, HEAD")
			http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
			return
		}
		if path == "/_beacon/api/contacts" && actions.List != nil {
			contacts, err := actions.List(request.Context())
			if err != nil {
				http.Error(response, localizedDiagnostic(request, err), http.StatusServiceUnavailable)
				return
			}
			if contacts == nil {
				contacts = []Contact{}
			}
			dashboard.serveJSON(response, request, struct {
				Contacts []Contact `json:"contacts"`
			}{contacts})
			return
		}
		if path == "/_beacon/api/contacts/invite" {
			format := request.URL.Query().Get("format")
			var create func(context.Context) (invite.Invitation, error)
			switch format {
			case "", "qr":
				create = actions.Invite
			case "sms":
				create = actions.SMSInvite
			default:
				http.Error(response, localizedMessage(request, "contacts.chooseFormat"), http.StatusBadRequest)
				return
			}
			if create == nil {
				http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
				return
			}
			invitation, err := create(request.Context())
			if err != nil {
				http.Error(response, localizedDiagnostic(request, err), http.StatusServiceUnavailable)
				return
			}
			dashboard.serveJSON(response, request, invitation)
			return
		}
		http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
		return
	}
	if path != "/_beacon/api/contacts/accept" && path != "/_beacon/api/contacts/verify" {
		http.NotFound(response, request)
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "POST")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if path == "/_beacon/api/contacts/accept" {
		var payload struct {
			Invite  string `json:"invite"`
			Petname string `json:"petname"`
		}
		if !dashboard.decodeMutation(response, request, &payload) {
			return
		}
		if actions.Accept == nil {
			http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
			return
		}
		if err := actions.Accept(request.Context(), payload.Invite, payload.Petname); err != nil {
			http.Error(response, localizedDiagnostic(request, err), contactErrorStatus(err))
			return
		}
	} else {
		var payload struct {
			PublicKey    string `json:"public_key"`
			SafetyNumber string `json:"safety_number"`
			Confirmed    bool   `json:"confirmed"`
		}
		if !dashboard.decodeMutation(response, request, &payload) {
			return
		}
		if !payload.Confirmed {
			http.Error(response, localizedMessage(request, "contacts.compareFirst"), http.StatusBadRequest)
			return
		}
		if actions.Confirm == nil {
			http.Error(response, localizedMessage(request, "contacts.errorUnavailable"), http.StatusServiceUnavailable)
			return
		}
		if err := actions.Confirm(request.Context(), payload.PublicKey, payload.SafetyNumber); err != nil {
			http.Error(response, localizedDiagnostic(request, err), contactErrorStatus(err))
			return
		}
	}
	response.WriteHeader(http.StatusNoContent)
}

func contactErrorStatus(err error) int {
	if errors.Is(err, addressbook.ErrFull) {
		return http.StatusConflict
	}
	for _, invalid := range []error{addressbook.ErrRecord, addressbook.ErrExpired, addressbook.ErrContact, addressbook.ErrSafetyNumber, invite.ErrInvalid, invite.ErrTooLarge, invite.ErrOwn, invite.ErrSpoken} {
		if errors.Is(err, invalid) {
			return http.StatusBadRequest
		}
	}
	return http.StatusServiceUnavailable
}
