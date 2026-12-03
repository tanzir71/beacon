package phone

import (
	"errors"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/events"
)

func (h *Handler) serveMessages(response http.ResponseWriter, request *http.Request) {
	credential, err := phoneCookie(request)
	if err != nil {
		h.sessionError(response, request, err)
		return
	}
	if request.URL.Path == Prefix+"api/people" {
		if !readMethod(response, request) {
			return
		}
		peers, err := h.options.Store.PhonePeers(request.Context(), credential)
		if err != nil {
			h.sessionError(response, request, err)
			return
		}
		for index := range peers {
			if peers[index].Host && h.options.HostName != nil {
				peers[index].Name = h.options.HostName()
			}
		}
		if h.options.RemotePeers != nil {
			remote, err := h.options.RemotePeers(request.Context())
			if err != nil {
				h.sessionError(response, request, err)
				return
			}
			connected := make(map[string]events.PhonePeer, len(remote))
			seen := make(map[string]bool, len(peers))
			for _, peer := range remote {
				if (peer.Path == events.PathBeacon || peer.Path == events.PathInternet) && peer.ObservedAt > 0 && peer.ObservedAt <= time.Now().Unix()+5 && peer.ExpiresAt > time.Now().Unix() && peer.ExpiresAt-peer.ObservedAt <= 60 {
					connected[peer.PublicKey] = peer
				}
			}
			for index := range peers {
				peer := &peers[index]
				seen[peer.PublicKey] = true
				if peer.OnComputer {
					continue
				}
				route, err := h.options.Store.HostedRoute(request.Context(), peer.PublicKey)
				if err != nil {
					h.sessionError(response, request, err)
					return
				}
				if current, ok := connected[route.Host]; ok {
					peer.Path, peer.ObservedAt, peer.ExpiresAt = current.Path, current.ObservedAt, current.ExpiresAt
					if route.ExpiresAt > 0 {
						peer.ExpiresAt = min(peer.ExpiresAt, route.ExpiresAt)
					}
					if route.Host == peer.PublicKey {
						peer.Name = current.Name
					}
				}
			}
			for _, peer := range remote {
				if _, ok := connected[peer.PublicKey]; ok && !seen[peer.PublicKey] && len(peers) < events.QueryLimit+1 {
					peer.OnComputer, peer.Host = false, false
					peers = append(peers, peer)
					seen[peer.PublicKey] = true
				}
			}
		}
		h.json(response, request, struct {
			People     []events.PhonePeer `json:"people"`
			ObservedAt int64              `json:"observed_at"`
		}{peers, time.Now().Unix()}, http.StatusOK)
		return
	}
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		messages, err := h.options.Store.PhoneMessages(request.Context(), credential, request.URL.Query().Get("peer"))
		if err != nil {
			h.sessionError(response, request, err)
			return
		}
		h.json(response, request, struct {
			Messages []events.Message `json:"messages"`
		}{messages}, http.StatusOK)
		return
	}
	if request.Method != http.MethodPost {
		response.Header().Set("Allow", "GET, HEAD, POST")
		response.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !sameOrigin(request) {
		h.fail(response, request, events.ErrPhoneSession, http.StatusForbidden)
		return
	}
	if _, err := h.options.Store.PhoneSession(request.Context(), credential); err != nil {
		h.sessionError(response, request, err)
		return
	}
	var payload struct {
		Recipient   string              `json:"recipient"`
		Body        string              `json:"body"`
		Attachments []events.Attachment `json:"attachments,omitempty"`
	}
	// All 4,096 UTF-8 bytes must fit even when JSON escapes each byte. The
	// content bound remains enforced by Events after the bounded strict decode.
	if !h.mutation(response, request, &payload, []string{"recipient", "body", "attachments"}, 40<<10) {
		return
	}
	var message events.Message
	if len(payload.Attachments) > 0 {
		store, ok := h.options.Store.(FileStore)
		if !ok {
			h.sessionError(response, request, events.ErrUnavailable)
			return
		}
		message, err = store.PhoneSendAttachments(request.Context(), credential, request.Header.Get("X-Beacon-Phone-CSRF"), payload.Recipient, payload.Body, payload.Attachments)
	} else {
		message, err = h.options.Store.PhoneSend(request.Context(), credential, request.Header.Get("X-Beacon-Phone-CSRF"), payload.Recipient, payload.Body)
	}
	if errors.Is(err, events.ErrPhoneSession) {
		h.fail(response, request, err, http.StatusForbidden)
		return
	}
	if err != nil {
		h.sessionError(response, request, err)
		return
	}
	h.json(response, request, message, http.StatusCreated)
}
