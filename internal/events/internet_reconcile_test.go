package events

import (
	"context"
	"testing"
	"time"

	"fiatjaf.com/nostr"
	"fiatjaf.com/nostr/nip77/negentropy"
	"fiatjaf.com/nostr/nip77/negentropy/storage/vector"
)

func TestInternetReconciliationFindsMoreThanQueryLimitAtIdenticalTimestamp(t *testing.T) {
	for _, known := range []int{0, QueryLimit} {
		local, remote := vector.New(), vector.New()
		for index := range QueryLimit + 1 {
			var id nostr.ID
			id[0], id[1] = byte(index>>8), byte(index)
			remote.Insert(100, id)
			if index < known {
				local.Insert(100, id)
			}
		}
		local.Seal()
		remote.Seal()
		client, server := negentropy.New(local, 4096, false, true), negentropy.New(remote, 4096, false, false)
		func() {
			defer client.Abort()
			defer server.Abort()
			wire := client.Start()
			missing := make(map[nostr.ID]bool)
			for round := range 256 {
				reply, err := server.Reconcile(wire)
				if err != nil {
					t.Fatal(err)
				}
				next, ids, err := reconcileInternetRound(t.Context(), client, reply)
				if err != nil {
					t.Fatal(err)
				}
				for _, id := range ids {
					missing[id] = true
				}
				if next == "" {
					if len(missing) != QueryLimit+1-known {
						t.Fatal("same-second/query-limit boundary lost packets", known, len(missing))
					}
					return
				}
				wire = next
				if round == 255 {
					t.Fatal("bounded SDK exchange never completed")
				}
			}
		}()
	}
}

func TestInternetReconciliationRefusesMalformedAndCancelledRounds(t *testing.T) {
	for _, wire := range []string{"", "zz", "6162", "61ffffffffffffffffffffffffffff"} {
		items := vector.New()
		items.Seal()
		client := negentropy.New(items, 4096, false, true)
		client.Start()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		_, _, err := reconcileInternetRound(ctx, client, wire)
		cancel()
		client.Abort()
		if err == nil {
			t.Fatal("malformed SDK round succeeded", wire)
		}
	}
	for _, wire := range []string{"", "zz", "6162", "61ffffffffffffffffffffffffffff", "61"} {
		items := vector.New()
		items.Seal()
		client := negentropy.New(items, 4096, false, true)
		client.Start()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		cancel()
		if _, _, err := reconcileInternetRound(ctx, client, wire); err == nil {
			t.Fatal("cancelled protocol round succeeded")
		}
		client.Abort()
	}
}

func FuzzInternetReconcileEnvelope(f *testing.F) {
	for _, wire := range []string{`["NEG-MSG","beacon-neg-1","61"]`, `["NEG-MSG","beacon-neg-1","zz"]`, `["NEG-ERR","beacon-neg-1","blocked: fixture"]`, `[]`, `null`} {
		f.Add([]byte(wire))
	}
	f.Fuzz(func(t *testing.T, wire []byte) {
		if len(wire) > 65536 {
			return
		}
		item, ok := parseInternetNeg(wire)
		if ok && item.negMessage != "" && !validReconcileMessage(item.negMessage) {
			t.Fatal("unbounded/noncanonical SDK input accepted")
		}
	})
}
