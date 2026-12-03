package main

import (
	"context"
	"errors"
	"time"

	"github.com/tanzir71/beacon/internal/events"
	peerlinks "github.com/tanzir71/beacon/internal/links"
)

func (runtime *peerRuntime) phoneRemotePeers(ctx context.Context) ([]events.PhonePeer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	peers := make([]events.PhonePeer, 0)
	seen := make(map[string]bool)
	now := time.Now()
	for _, peer := range runtime.links.PrivatePeerFamilies(time.Minute) {
		if now.Sub(peer.LastSeen) < 0 || now.Sub(peer.LastSeen) >= time.Minute {
			continue
		}
		kind := events.PathKind(peer.Family)
		allowed := kind == events.PathBeacon && runtime.peerPathsAllowed() || kind == events.PathInternet && runtime.peerInternetPathsAllowed()
		if !allowed || seen[peer.NostrPublicKey] {
			continue
		}
		name := peer.DisplayName
		if name == peer.PeerID {
			name = ""
		} // Let the phone show its short identity fallback, not a transport implementation identifier.
		peers = append(peers, events.PhonePeer{PublicKey: peer.NostrPublicKey, Name: name, Path: kind, ObservedAt: peer.LastSeen.Unix(), ExpiresAt: peer.LastSeen.Add(time.Minute).Unix()})
		seen[peer.NostrPublicKey] = true
	}
	return peers, nil
}

func (runtime *peerRuntime) phoneMessagePaths(ctx context.Context, author, recipient string) ([]events.DeliveryPath, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	paths := make([]events.DeliveryPath, 0, 2)
	for _, kind := range []events.PathKind{events.PathBeacon, events.PathInternet} {
		paths = append(paths, events.DeliveryPath{Kind: kind, Deliver: func(ctx context.Context, to string, payload []byte) (events.DeliveryResult, error) {
			if to != recipient {
				return events.DeliveryResult{}, events.ErrDeliveryPaths
			}
			return runtime.deliverHosted(ctx, kind, author, to, payload)
		}})
	}
	if runtime.allowLAN && runtime.deliveryPolicy().Allows("beacon", true) {
		if targets, err := runtime.links.MailboxTargets(ctx); err == nil {
			for _, mailbox := range targets {
				if runtime.links.HostedMailboxSupported(ctx, mailbox) {
					paths = append(paths, events.DeliveryPath{Kind: events.PathBeaconMailbox, Deliver: runtime.deliverToHostedMailbox})
					break
				}
			}
		}
	}
	return paths, nil
}

func (runtime *peerRuntime) deliverHosted(ctx context.Context, kind events.PathKind, author, recipient string, payload []byte) (events.DeliveryResult, error) {
	allowed := func() bool {
		if kind == events.PathBeacon {
			return runtime.peerPathsAllowed()
		}
		return kind == events.PathInternet && runtime.peerInternetPathsAllowed()
	}
	if !allowed() {
		return events.DeliveryResult{}, events.ErrNoPath
	}
	route, err := runtime.events.HostedRouteHint(ctx, recipient)
	if err != nil {
		return events.DeliveryResult{}, err
	}
	host := route.Host
	if events.OriginalOfferID(ctx) != "" {
		runtime.contacts.AllowIncoming(host)
	}
	wire, err := runtime.events.PrepareHosted(ctx, author, recipient, payload)
	if err != nil {
		return events.DeliveryResult{}, err
	}
	finish := func() (events.DeliveryResult, error) {
		confirmed, err := runtime.events.HostedAcknowledged(ctx, author, recipient, host, kind)
		if err != nil {
			return events.DeliveryResult{}, err
		}
		return events.DeliveryResult{Accepted: confirmed || events.OriginalOfferID(ctx) != "", Acknowledged: confirmed}, nil
	}
	// Original -> recipient receipt -> terminal proof. Each native exchange is
	// admitted independently and never holds a SQL transaction over the stream.
	for step := 0; step < 2; step++ {
		current, err := runtime.events.HostedRouteHint(ctx, recipient)
		if err != nil {
			return events.DeliveryResult{}, err
		}
		if !allowed() || current.Host != host {
			return events.DeliveryResult{}, events.ErrNoPath
		}
		reply, err := runtime.links.ExchangeHostedVia(ctx, string(kind), host, wire)
		if errors.Is(err, peerlinks.ErrPeerUnavailable) || errors.Is(err, peerlinks.ErrNotRunning) || errors.Is(err, peerlinks.ErrBusy) {
			return events.DeliveryResult{}, events.ErrNoPath
		}
		if err != nil {
			return events.DeliveryResult{}, err
		}
		if len(reply) == 0 {
			return finish()
		}
		wire, err = runtime.events.ReceiveHosted(ctx, kind, host, reply)
		if err != nil {
			return events.DeliveryResult{}, err
		}
		if len(wire) == 0 {
			return finish()
		}
	}
	return events.DeliveryResult{}, events.ErrDeliveryPaths
}
