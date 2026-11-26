package events

import (
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func TestInternetKeepaliveJitterStaysWithinTrafficPolicy(t *testing.T) {
	for range 1000 {
		delay := policy.InternetKeepaliveDelay()
		if delay < 25*time.Second || delay > 30*time.Second {
			t.Fatal("keepalive outside fixed jitter policy", delay)
		}
	}
}
