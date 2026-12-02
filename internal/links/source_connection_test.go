package links

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestIntroducedConnectionsRetireWithSource(t *testing.T) {
	for _, protocol := range []string{"tcp", "quic-v1"} {
		for _, action := range []string{"book-close", "record-refresh", "offline-refresh", "seed-disable", "owner-stop"} {
			t.Run(protocol+"/"+action, func(t *testing.T) {
				a := loopbackService(t, protocol, nil)
				b := loopbackService(t, protocol, func(context.Context, string, []byte) error { return nil })
				startTestService(t, a)
				startTestService(t, b)
				owner, stopOwner := context.WithCancel(t.Context())
				defer stopOwner()
				book, err := addressbook.OpenFor(t.Context(), owner, filepath.Join(t.TempDir(), "book.db"), a.opts.Identity)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				now := time.Now()
				var wire []byte
				var receipt *addressbook.DialReservation
				var info peer.AddrInfo
				var review addressbook.SeedReview
				if action == "seed-disable" {
					var route addressbook.SeedRoute
					route, review = approvedSeedRoute(t, book, b, b.Addresses())
					receipt, err = book.ReserveSeedDial(t.Context(), route, now)
					if err == nil {
						info, err = seedIntroduction(route)
					}
				} else {
					wire = routeRecord(t, b, b.Addresses(), now)
					if _, err := book.Import(t.Context(), wire, now); err != nil {
						t.Fatal(err)
					}
					receipt, err = book.ReserveDial(t.Context(), wire, now)
					if err == nil {
						info, _, _, err = recordIntroduction(wire, now)
					}
				}
				if err != nil || !receipt.Granted() {
					t.Fatal("no reserved introduction", err)
				}
				if err := a.introduceWithRecord(t.Context(), a.scope, info, false, wire, receipt); err != nil {
					t.Fatal(err)
				}
				// Ending the short introduction must leave a usable authenticated connection.
				if err := a.Send(t.Context(), b.opts.Identity.NostrPublicKey().Hex(), []byte("live source")); err != nil {
					t.Fatal("introduction cleanup retired a live source", err)
				}
				switch action {
				case "book-close":
					if err := book.Close(); err != nil {
						t.Fatal(err)
					}
				case "record-refresh", "offline-refresh":
					newer := routeRecord(t, b, b.Addresses(), now.Add(time.Second))
					if action == "record-refresh" {
						if _, err := book.Import(t.Context(), newer, now); err != nil {
							t.Fatal(err)
						}
					} else {
						source, err := addressbook.Open(t.Context(), filepath.Join(t.TempDir(), "source.db"), testIdentity(t))
						if err != nil {
							t.Fatal(err)
						}
						defer func() { _ = source.Close() }()
						if _, err := source.Import(t.Context(), newer, now); err != nil {
							t.Fatal(err)
						}
						snapshot, err := source.ExportOffline(t.Context())
						if err != nil {
							t.Fatal(err)
						}
						if _, err := book.MergeOffline(t.Context(), snapshot, now); err != nil {
							t.Fatal(err)
						}
					}
				case "seed-disable":
					if _, err := book.SetSeedEnabled(t.Context(), review.Key, false, now); err != nil {
						t.Fatal(err)
					}
				case "owner-stop":
					stopOwner()
				}
				deadline := time.Now().Add(time.Second)
				for a.scope.h.Network().Connectedness(b.opts.Identity.PeerID()) == network.Connected {
					if time.Now().After(deadline) {
						t.Fatal("connection outlived its source", action)
					}
					time.Sleep(time.Millisecond)
				}
			})
		}
	}
}
