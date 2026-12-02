package main

import (
	"context"
	"time"

	"github.com/tanzir71/beacon/internal/invite"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

func (runtime *peerRuntime) contactSnapshot(ctx context.Context) ([]dashboard.Contact, error) {
	contacts, err := runtime.contacts.List(ctx)
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, p := range runtime.links.Peers() {
		live[p.NostrPublicKey] = true
	}
	now := time.Now().Unix()
	result := make([]dashboard.Contact, 0, len(contacts))
	for _, c := range contacts {
		result = append(result, dashboard.Contact{PublicKey: c.PublicKey, PeerID: c.PeerID, Name: c.Name, Verified: c.VerifiedAt > 0, VerifiedAt: c.VerifiedAt, ExpiresAt: c.ExpiresAt, RecordExpired: c.ExpiresAt <= now, SafetyNumber: c.SafetyNumber, Reachable: live[c.PublicKey]})
	}
	return result, nil
}

func (runtime *peerRuntime) createInvite(ctx context.Context) (invite.Invitation, error) {
	if runtime.links.LighthouseSnapshot().Active {
		wire, err := runtime.links.LocalRecord(ctx)
		if err != nil {
			return invite.Invitation{}, err
		}
		return runtime.contacts.CreateInviteRecord(ctx, wire)
	}
	return runtime.contacts.CreateInvite(ctx, runtime.links.Addresses())
}

func (runtime *peerRuntime) createSMSInvite(ctx context.Context) (invite.Invitation, error) {
	return runtime.contacts.CreateSMSInvite(ctx, runtime.links.Addresses())
}

func (runtime *peerRuntime) acceptSpoken(ctx context.Context, public, words, name string) error {
	wire, err := runtime.links.JoinSpoken(ctx, public, words)
	if err != nil {
		return err
	}
	text, err := invite.EncodeQR(wire, time.Now())
	if err != nil {
		return err
	}
	return runtime.contacts.Accept(ctx, text, name)
}
