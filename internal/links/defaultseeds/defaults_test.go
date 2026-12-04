package defaultseeds_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/addressbook"
	"github.com/tanzir71/beacon/internal/links/defaultseeds"
)

func TestApprovedCompiledInternetDocumentSmoke(t *testing.T) {
	wire, review, err := addressbook.ReviewBundledInternetSeeds(defaultseeds.Document(), time.Now())
	if err != nil || wire == nil || !review.Valid {
		t.Fatal("compiled defaults need a current verified publisher document", review, err)
	}
	want := []string{"wss://nos.lol", "wss://nostr.bitcoiner.social", "wss://relay.ditto.pub"}
	if !slices.Equal(review.InternetEndpoints, want) || len(review.Signers) != 1 || review.Signers[0].PublicKey != "ff67ec8787a977bf1fcfa5da3bcc39b6ab4d688d34861cf5ba0a184df0ac3f64" || !review.Signers[0].Verified {
		t.Fatal("compiled document differs from the owner-approved list/publisher", review)
	}
}
