package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/squares"
)

func (p *peerRuntime) squarePeers() []string {
	result := []string{}
	for _, peer := range p.links.PrivatePeerFamilies(time.Minute) {
		for _, family := range peer.Families {
			if p.deliveryPolicy().Allows(family, false) {
				result = append(result, peer.NostrPublicKey)
				break
			}
		}
	}
	return result
}

func (p *peerRuntime) exchangeSquare(ctx context.Context, public string, value squares.Exchange) (squares.Exchange, error) {
	wire, err := squares.Encode(value)
	if err != nil {
		return squares.Exchange{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://beacon-peer"+squares.Endpoint, bytes.NewReader(wire))
	if err != nil {
		return squares.Exchange{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	for _, peer := range p.links.PrivatePeerFamilies(time.Minute) {
		if peer.NostrPublicKey != public {
			continue
		}
		for _, family := range peer.Families {
			if !p.deliveryPolicy().Allows(family, false) {
				continue
			}
			response, err := p.links.RoundTripPeerHTTP(ctx, family, public, request)
			if err != nil {
				return squares.Exchange{}, err
			}
			defer func() { _ = response.Body.Close() }()
			if response.StatusCode != http.StatusOK {
				return squares.Exchange{}, squares.ErrPost
			}
			body, err := io.ReadAll(io.LimitReader(response.Body, squares.MaxFrameBytes+1))
			if err != nil {
				return squares.Exchange{}, err
			}
			return squares.Decode(body)
		}
	}
	return squares.Exchange{}, events.ErrNoPath
}

// This is reached only from Links' existing authenticated native HTTP stream.
// Ordinary LAN/browser routes never mount this peer exchange handler.
func (p *peerRuntime) serveSquareExchange(ctx context.Context, secured string, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.URL.RawPath != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, squares.MaxFrameBytes+1))
	if err != nil || len(body) > squares.MaxFrameBytes {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	value, err := squares.Decode(body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	response, err := p.events.SquareExchange(ctx, secured, value)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, events.ErrSquareDisabled) {
			status = http.StatusForbidden
		} else if errors.Is(err, events.ErrSquareRate) || errors.Is(err, events.ErrBusy) {
			status = http.StatusTooManyRequests
		} else if errors.Is(err, events.ErrUnavailable) {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, i18n.ErrorText(i18n.Select(r), err), status)
		return
	}
	wire, err := squares.Encode(response)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(wire)
}
