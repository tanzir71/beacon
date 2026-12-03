package events

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"fiatjaf.com/nostr"
)

func TestHostedPhoneBindingSmoke(t *testing.T) {
	a := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "a.db")})
	b := NewService(Options{Identity: newIdentity(t), DatabasePath: filepath.Join(t.TempDir(), "b.db")})
	start(t, a)
	stopB := start(t, b)
	phone := joinMessagePhone(t, a, "Remote phone")
	to := b.options.Identity.NostrPublicKey().Hex()
	message, err := a.PhoneSend(t.Context(), phone.Credential, phone.CSRFToken, to, "hosted private smoke message")
	if err != nil {
		t.Fatal(err)
	}
	scope, ctx, release, err := a.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var payload []byte
	err = scope.db.QueryRowContext(ctx, "SELECT wrapped FROM phone_messages WHERE owner=? AND id=?", phone.Guest.PublicKey, message.ID).Scan(&payload)
	release()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := a.PrepareHosted(t.Context(), phone.Guest.PublicKey, to, payload)
	if err != nil {
		t.Fatal(err)
	}
	securedHost := a.options.Identity.NostrPublicKey().Hex()
	if _, err := b.ReceiveHosted(t.Context(), PathBeacon, newIdentity(t).NostrPublicKey().Hex(), wire); err == nil {
		t.Fatal("phone claim accepted for another secured host")
	}
	var packet hostedPacket
	if json.Unmarshal(wire, &packet) != nil {
		t.Fatal("packet")
	}
	packet.Claim.Content += " "
	forged, _ := json.Marshal(packet)
	if _, err := b.ReceiveHosted(t.Context(), PathBeacon, securedHost, forged); err == nil {
		t.Fatal("tampered phone host claim accepted")
	}
	receipt, err := b.ReceiveHosted(t.Context(), PathBeacon, securedHost, wire)
	if err != nil || len(receipt) == 0 {
		t.Fatal("recipient commit", err)
	}
	offers, err := b.PendingReceipts(t.Context())
	if err != nil || len(offers) != 1 {
		t.Fatal("durable return", offers, err)
	}
	offer := offers[0]
	proofContext := context.WithValue(t.Context(), hostedControlKey{}, hostedControlRef{id: offer.id, kind: offer.Kind, generation: offer.generation})
	if acknowledged, err := b.HostedAcknowledged(proofContext, to, phone.Guest.PublicKey, securedHost, PathBeacon); err != nil || acknowledged {
		t.Fatal("host ACK substituted for phone's signed consumption", acknowledged, err)
	}
	terminal, err := a.ReceiveHosted(t.Context(), PathBeacon, to, receipt)
	if err != nil || len(terminal) == 0 {
		t.Fatal("phone receipt", err)
	}
	if reply, err := b.ReceiveHosted(t.Context(), PathBeacon, securedHost, terminal); err != nil || len(reply) != 0 {
		t.Fatal("terminal consumption", err)
	}
	if acknowledged, err := b.HostedAcknowledged(proofContext, to, phone.Guest.PublicKey, securedHost, PathBeacon); err != nil || !acknowledged {
		t.Fatal("signed terminal proof not recognized", acknowledged, err)
	}
	confirmed, err := a.HostedConfirmed(t.Context(), phone.Guest.PublicKey, to, message.ID, PathBeacon)
	if err != nil || !confirmed {
		t.Fatal("original-specific recipient confirmation", err)
	}
	// A real SDK-signed historical binding survives restart as an inert hint,
	// never as live reach or authority to accept an expired phone assertion.
	scope, ctx, release, err = a.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	phoneKey, err := a.heldPhone(ctx, scope.db, phone.Guest.PublicKey)
	release()
	if err != nil {
		t.Fatal(err)
	}
	issued := time.Now().Add(-25 * time.Hour).Unix()
	expired := nostr.Event{Kind: nostr.KindApplicationSpecificData, CreatedAt: nostr.Timestamp(issued), Tags: nostr.Tags{{"d", hostedRouteDomain}}}
	content, _ := json.Marshal(hostedClaim{Version: 1, Host: securedHost, ExpiresAt: issued + int64(hostedRouteLifetime/time.Second)})
	expired.Content = string(content)
	if err := phoneKey.Signer().SignEvent(t.Context(), &expired); err != nil {
		t.Fatal(err)
	}
	packet.Claim = &expired
	expiredWire, _ := json.Marshal(packet)
	if _, err := b.ReceiveHosted(t.Context(), PathBeacon, securedHost, expiredWire); err == nil {
		t.Fatal("expired incoming claim accepted")
	}
	encoded, _ := json.Marshal(expired)
	sealed, err := b.options.Identity.Signer().Encrypt(t.Context(), string(encoded), b.options.Identity.NostrPublicKey())
	if err != nil {
		t.Fatal(err)
	}
	scope, ctx, release, err = b.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, err = scope.db.ExecContext(ctx, "UPDATE hosted_routes SET expires=?,record=? WHERE public=?", issued+int64(hostedRouteLifetime/time.Second), sealed, phone.Guest.PublicKey)
	release()
	if err != nil {
		t.Fatal(err)
	}
	stopB()
	start(t, b)
	host, known, err := b.HostedHost(t.Context(), phone.Guest.PublicKey)
	if err != nil || known || host != phone.Guest.PublicKey {
		t.Fatal("expired route claimed live", host, known, err)
	}
	hint, err := b.HostedRouteHint(t.Context(), phone.Guest.PublicKey)
	if err != nil || hint.Host != securedHost || hint.ExpiresAt > time.Now().Unix() {
		t.Fatal("historical hint lost", hint, err)
	}
	if _, err := b.ReceiveHosted(t.Context(), PathBeacon, securedHost, wire); err != nil {
		t.Fatal("fresh authenticated replay could not renew route", err)
	}
	host, known, err = b.HostedHost(t.Context(), phone.Guest.PublicKey)
	if err != nil || !known || host != securedHost {
		t.Fatal("renewed signed return route", host, known, err)
	}
	root, err := b.Messages(t.Context(), phone.Guest.PublicKey)
	if err != nil || len(root) != 1 || root[0].From != phone.Guest.PublicKey {
		t.Fatal("remote phone author", root, err)
	}
	store, err := readStoreFile(b.options.DatabasePath)
	if err != nil || bytes.Contains(store, []byte(message.Body)) {
		t.Fatal("plaintext store", err)
	}
}
