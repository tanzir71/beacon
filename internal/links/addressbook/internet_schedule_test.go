package addressbook

import (
	"testing"
)

func TestInternetRetryScheduleIsReadOnlyAndCannotResetOnSourceChanges(t *testing.T) {
	book, route, reservation := internetDNSFixture(t, "wss://schedule.example/inbox")
	for range 2 {
		due, err := book.InternetRetryAt(t.Context(), route, recordTime)
		if err != nil || !due.Equal(reservation.NextAttempt()) {
			t.Fatal("read-only schedule lost durable due time", due, err)
		}
	}
	if next, err := book.ReserveInternetDial(t.Context(), route, recordTime); err != nil || next.Granted() || !next.NextAttempt().Equal(reservation.NextAttempt()) {
		t.Fatal("schedule observation spent or reset a retry", err)
	}
	if _, err := book.SetSeedEnabled(t.Context(), route.ListKey, false, recordTime); err != nil {
		t.Fatal(err)
	}
	if _, err := book.InternetRetryAt(t.Context(), route, recordTime); err == nil {
		t.Fatal("revoked source supplied a usable schedule")
	}
}
