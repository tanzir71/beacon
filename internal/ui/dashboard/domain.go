package dashboard

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
)

// Person contains only facts supplied by the links/address-book owner.
type Person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PeerID    string `json:"peer_id"`
	LastSeen  int64  `json:"last_seen"`
	Reachable bool   `json:"reachable"`
	Transport string `json:"transport"`
	Legacy    bool   `json:"legacy,omitempty"`
}

// IdentityInfo is the local public identity, never its private key.
type IdentityInfo struct {
	PublicKey string `json:"public_key"`
	PeerID    string `json:"peer_id"`
	Name      string `json:"name"`
}

// PeopleSnapshot distinguishes an available empty list from an absent service.
// DiscoveryAvailable reports Links separately so an offline installation keeps
// its public identity. The HTTP boundary stamps ObservedAt in server Unix seconds;
// clients combine that clock with their own elapsed request time for freshness.
type PeopleSnapshot struct {
	People             []Person     `json:"people"`
	Identity           IdentityInfo `json:"identity"`
	Available          bool         `json:"available"`
	DiscoveryAvailable bool         `json:"discovery_available"`
	ObservedAt         int64        `json:"observed_at"`
}

// Message is a stored event and its private delivery evidence. CreatedAt is Unix
// seconds; confirmation/attempt observation times are Unix milliseconds.
type Message struct {
	ID               string              `json:"id"`
	From             string              `json:"from"`
	To               string              `json:"to"`
	Body             string              `json:"body"`
	Attachments      []events.Attachment `json:"attachments,omitempty"`
	CreatedAt        int64               `json:"created_at"`
	Status           string              `json:"status"`
	Path             string              `json:"path"`
	FirstPath        string              `json:"first_path,omitempty"`
	Paths            []MessagePath       `json:"paths,omitempty"`
	ConfirmedAt      int64               `json:"confirmed_at,omitempty"` // Local observation, Unix milliseconds.
	Receipts         []MessageReceipt    `json:"receipts,omitempty"`
	Mailbox          string              `json:"mailbox,omitempty"`
	MailboxExpiresAt int64               `json:"mailbox_expires_at,omitempty"` // Unix seconds, signed retention deadline.
}

// MessageReceipt is private authenticated device evidence, separate from offers.
type MessageReceipt struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	ReceivedAt int64  `json:"received_at"`
}

// MessagePath is private sender evidence for one bounded logical delivery lane.
// Its counts describe offers, not actual transport calls or remote retention.
type MessagePath struct {
	Kind       string            `json:"kind"`
	Status     string            `json:"status"`
	Offers     uint64            `json:"offers"`
	StartedAt  int64             `json:"started_at"`
	FinishedAt int64             `json:"finished_at,omitempty"`
	Outcomes   map[string]uint64 `json:"outcomes"`
	Recent     []MessageAttempt  `json:"recent"`
}

// MessageAttempt is one retained recent offer; times are Unix milliseconds.
type MessageAttempt struct {
	Offer      uint64 `json:"offer"`
	Status     string `json:"status"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at,omitempty"`
}

// decodeMutation retains the shared CSRF/origin boundary and accepts exactly one
// bounded JSON value. A small body limit also bounds pathological JSON strings.
func (dashboard *handler) decodeMutation(response http.ResponseWriter, request *http.Request, value any) bool {
	if !dashboard.authorizeMutation(response, request) {
		return false
	}
	request.Body = http.MaxBytesReader(response, request.Body, 40<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(value)
	if err == nil {
		var extra any
		if trailing := decoder.Decode(&extra); !errors.Is(trailing, io.EOF) {
			err = trailing
			if err == nil {
				err = i18n.Errorf("service.errorTrailingJSONValue")
			}
		}
	}
	if err != nil {
		status := http.StatusBadRequest
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(response, localizedMessage(request, "uiSendOneJSONObjectWithinTheRequest"), status)
		return false
	}
	return true
}

func (dashboard *handler) serveDomain(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	isPeople := request.URL.Path == "/_beacon/api/people"
	if request.Method == http.MethodPost && !isPeople {
		var payload struct {
			Recipient   string              `json:"recipient"`
			Body        string              `json:"body"`
			Attachments []events.Attachment `json:"attachments,omitempty"`
		}
		if !dashboard.decodeMutation(response, request, &payload) {
			return
		}
		if len(payload.Body) > delivery.MaxBodyBytes {
			http.Error(response, localizedMessage(request, "uiMessageBodyExceeds4096UTF8Bytes"), http.StatusRequestEntityTooLarge)
			return
		}
		if strings.TrimSpace(payload.Recipient) == "" || len(payload.Recipient) > 256 || len(payload.Attachments) > events.MaxAttachments || strings.TrimSpace(payload.Body) == "" && len(payload.Attachments) == 0 {
			http.Error(response, localizedMessage(request, "uiChooseARecipientAndEnterAMessage"), http.StatusBadRequest)
			return
		}
		if len(payload.Attachments) == 0 && dashboard.sendMessage == nil || len(payload.Attachments) > 0 && dashboard.sendAttachments == nil {
			http.Error(response, localizedMessage(request, "uiMessagingUnavailableInThisBuild"), http.StatusServiceUnavailable)
			return
		}
		var message Message
		var err error
		if len(payload.Attachments) > 0 {
			message, err = dashboard.sendAttachments(request.Context(), payload.Recipient, payload.Body, payload.Attachments)
		} else {
			message, err = dashboard.sendMessage(request.Context(), payload.Recipient, payload.Body)
		}
		if err != nil {
			http.Error(response, localizedMessage(request, "uiMessageNotAcceptedDetail")+localizedDiagnostic(request, err), http.StatusServiceUnavailable)
			return
		}
		dashboard.serveJSONStatus(response, request, message, http.StatusAccepted)
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		allow := "GET, HEAD"
		if !isPeople {
			allow += ", POST"
		}
		response.Header().Set("Allow", allow)
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if isPeople {
		if dashboard.people == nil {
			http.Error(response, localizedMessage(request, "uiPeopleUnavailableInThisBuild"), http.StatusServiceUnavailable)
			return
		}
		snapshot, err := dashboard.people(request.Context())
		if err != nil || !snapshot.Available {
			http.Error(response, localizedMessage(request, "uiPeopleUnavailableNoCurrentDiscoverySnapshotIs"), http.StatusServiceUnavailable)
			return
		}
		if snapshot.People == nil {
			snapshot.People = []Person{}
		}
		snapshot.ObservedAt = time.Now().Unix()
		dashboard.serveJSON(response, request, snapshot)
		return
	}
	peer := request.URL.Query().Get("peer")
	if strings.TrimSpace(peer) == "" || len(peer) > 256 {
		http.Error(response, localizedMessage(request, "uiChooseAConversation"), http.StatusBadRequest)
		return
	}
	if dashboard.messages == nil {
		http.Error(response, localizedMessage(request, "uiMessagingUnavailableInThisBuild"), http.StatusServiceUnavailable)
		return
	}
	messages, err := dashboard.messages(request.Context(), peer)
	if err != nil {
		http.Error(response, localizedMessage(request, "uiMessagesUnavailableTheConversationCouldNotBe"), http.StatusServiceUnavailable)
		return
	}
	if messages == nil {
		messages = []Message{}
	}
	dashboard.serveJSON(response, request, struct {
		Messages []Message `json:"messages"`
	}{messages})
}
