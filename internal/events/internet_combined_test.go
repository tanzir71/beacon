package events

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestCombinedInternetDeviceProofIsVisibleWhileOtherBackendStillRuns(t *testing.T) {
	a, b := newIdentity(t), newIdentity(t)
	receiver := NewService(Options{Identity: b, DatabasePath: filepath.Join(t.TempDir(), "receiver.db")})
	start(t, receiver)
	public, beacon := make(chan struct{}), make(chan struct{})
	var releasePublic, releaseBeacon sync.Once
	defer releasePublic.Do(func() { close(public) })
	defer releaseBeacon.Do(func() { close(beacon) })
	started := make(chan PathKind, 2)
	sender := NewService(Options{Identity: a, DatabasePath: filepath.Join(t.TempDir(), "sender.db"), Paths: func(context.Context, string) ([]DeliveryPath, error) {
		return []DeliveryPath{
			{Kind: PathInternet, Deliver: combineInternetDelivery(
				func(ctx context.Context, _ string, packet []byte) (DeliveryResult, error) {
					err := receiver.ReceivePeerVia(ctx, PathInternet, a.NostrPublicKey().Hex(), packet)
					return DeliveryResult{Acknowledged: err == nil}, err
				},
				func(ctx context.Context, _ string, _ []byte) (DeliveryResult, error) {
					started <- PathInternet
					select {
					case <-public:
						return DeliveryResult{Accepted: true}, nil
					case <-ctx.Done():
						return DeliveryResult{}, ctx.Err()
					}
				},
			)},
			{Kind: PathBeacon, Deliver: func(ctx context.Context, _ string, packet []byte) (DeliveryResult, error) {
				started <- PathBeacon
				select {
				case <-beacon:
					err := receiver.Receive(ctx, a.NostrPublicKey().Hex(), packet)
					return DeliveryResult{Acknowledged: err == nil}, err
				case <-ctx.Done():
					return DeliveryResult{}, ctx.Err()
				}
			}},
		}, nil
	}})
	start(t, sender)
	message, err := sender.Send(t.Context(), b.NostrPublicKey().Hex(), "One event, one Internet lane, two concrete backends")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("one concrete path delayed another")
		}
	}
	eventually(t, func() bool {
		value := messages(t, sender, b)[0]
		return value.FirstPath == PathInternet && value.Status == "delivered" && value.Paths[1].Outcomes.Delivered == 1
	})
	releaseBeacon.Do(func() { close(beacon) })
	releasePublic.Do(func() { close(public) })
	eventually(t, func() bool {
		value := messages(t, sender, b)[0]
		return value.Paths[0].Status == "delivered" && value.Paths[1].Outcomes.Delivered == 1
	})
	stored := messages(t, receiver, a)
	if len(stored) != 1 || stored[0].ID != message.ID || stored[0].Path != "internet" {
		t.Fatal("source family or deduplicated recipient evidence changed", stored)
	}
}

func TestCombinedInternetReportsDeviceAckBeforeJoiningPublicAcceptance(t *testing.T) {
	publicStarted := make(chan struct{})
	publicRelease := make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(publicRelease) })
	combine := combineInternetDelivery(
		func(context.Context, string, []byte) (DeliveryResult, error) {
			return DeliveryResult{Acknowledged: true}, nil
		},
		func(ctx context.Context, _ string, payload []byte) (DeliveryResult, error) {
			close(publicStarted)
			payload[0] = '!'
			select {
			case <-ctx.Done():
				return DeliveryResult{}, ctx.Err()
			case <-publicRelease:
				return DeliveryResult{Accepted: true}, nil
			}
		},
	)
	payload := []byte("gift-wrapped event")
	results, join := startPathOffers(t.Context(), []DeliveryPath{{Kind: PathInternet, Deliver: combine}}, "recipient", payload, true)
	<-publicStarted
	select {
	case result := <-results:
		if !result.progress || !result.result.Acknowledged || result.kind != PathInternet {
			t.Fatal("first device proof was hidden behind the public backend", result)
		}
	case <-time.After(time.Second):
		t.Fatal("device acknowledgement waited for public acceptance")
	}
	joined := make(chan struct{})
	go func() { join(); close(joined) }()
	select {
	case <-joined:
		t.Fatal("Internet offer failed to own its unfinished backend")
	default:
	}
	release.Do(func() { close(publicRelease) })
	select {
	case result := <-results:
		if result.progress || !result.result.Acknowledged || !result.result.Accepted || result.err != nil {
			t.Fatal("combined final evidence lost one backend", result)
		}
	case <-time.After(time.Second):
		t.Fatal("combined Internet offer did not finish")
	}
	<-joined
	if string(payload) != "gift-wrapped event" {
		t.Fatal("sub-backends shared mutable caller ciphertext")
	}
}

func TestCombinedInternetPublicAcceptanceNeverBecomesDeviceDelivery(t *testing.T) {
	accepted := func(context.Context, string, []byte) (DeliveryResult, error) {
		return DeliveryResult{Accepted: true}, nil
	}
	unavailable := func(context.Context, string, []byte) (DeliveryResult, error) {
		return DeliveryResult{}, ErrNoPath
	}
	result, err := combineInternetDelivery(unavailable, accepted)(t.Context(), "recipient", []byte("ciphertext"))
	if err != nil || !result.Accepted || result.Acknowledged {
		t.Fatal("public acceptance was promoted to device confirmation", result, err)
	}
}
