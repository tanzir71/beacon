package addressbook

import (
	"path/filepath"
	"testing"
)

func TestExchangePagesRetainPositionsAndExcludePrivateMetadata(t *testing.T) {
	owner := testIdentity(t)
	b, err := Open(t.Context(), filepath.Join(t.TempDir(), "book.db"), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	for i := 0; i < 9; i++ {
		id := testIdentity(t)
		wire := signedRecord(t, id, testRecord(id, recordTime))
		if _, err := b.Accept(t.Context(), wire, "Private local name", recordTime); err != nil {
			t.Fatal(err)
		}
	}
	cursor, total := 0, 0
	seen := make(map[string]bool)
	for i := 0; i < 5; i++ {
		page, next, err := b.ExchangePage(t.Context(), cursor, 3)
		if err != nil || len(page) > 3 {
			t.Fatal("unbounded page", len(page), err)
		}
		for _, wire := range page {
			r, err := Verify(wire, recordTime)
			if err != nil || seen[r.PublicKey] {
				t.Fatal("bad/duplicate public record", err)
			}
			seen[r.PublicKey] = true
			total++
		}
		if next == 0 {
			break
		}
		cursor = next
	}
	if total != 9 {
		t.Fatal("pagination lost records", total)
	}
	for _, pair := range [][2]int{{-1, 3}, {501, 3}, {0, 9}} {
		if _, _, err := b.ExchangePage(t.Context(), pair[0], pair[1]); err == nil {
			t.Fatal("out-of-bounds page accepted", pair)
		}
	}
}
