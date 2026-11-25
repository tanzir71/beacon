package server

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
)

const maximumEventClients = 64

type eventHub struct {
	mu      sync.Mutex
	clients map[chan struct{}]struct{}
}

func newEventHub() *eventHub {
	return &eventHub{clients: make(map[chan struct{}]struct{})}
}

func (hub *eventHub) serveHTTP(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		response.Header().Set("Allow", http.MethodGet)
		writeControlError(response, request, "service.httpStreamUseGET", http.StatusMethodNotAllowed)
		return
	}
	flusher, supported := response.(http.Flusher)
	if !supported {
		writeControlError(response, request, "service.httpStreamUnsupported", http.StatusInternalServerError)
		return
	}
	if err := http.NewResponseController(response).SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		writeControlError(response, request, "service.httpStreamPrepareFailed", http.StatusInternalServerError)
		return
	}
	client, registered := hub.register()
	if !registered {
		writeControlError(response, request, "service.httpStreamLimit", http.StatusServiceUnavailable)
		return
	}
	defer hub.unregister(client)

	response.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(response, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	for {
		select {
		case <-request.Context().Done():
			return
		case <-client:
			if _, err := fmt.Fprint(response, "event: apps-changed\ndata: {}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (hub *eventHub) publish() {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for client := range hub.clients {
		select {
		case client <- struct{}{}:
		default:
			// A slow dashboard needs only the newest immutable app snapshot.
		}
	}
}

func (hub *eventHub) register() (chan struct{}, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if len(hub.clients) >= maximumEventClients {
		return nil, false
	}
	client := make(chan struct{}, 1)
	hub.clients[client] = struct{}{}
	return client, true
}

func (hub *eventHub) unregister(client chan struct{}) {
	hub.mu.Lock()
	delete(hub.clients, client)
	hub.mu.Unlock()
}

// HTTP refusals are human-facing; successful event names and payloads stay wire data.
func writeControlError(response http.ResponseWriter, request *http.Request, key string, status int) {
	locale := i18n.Select(request)
	response.Header().Set("Content-Language", i18n.Language(locale))
	response.Header().Add("Vary", "Accept-Language")
	http.Error(response, i18n.Text(locale, key), status)
}
