//go:build windows

package activity

import (
	"context"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsActivityTickWrapAndFutureInputFailClosed(t *testing.T) {
	if unsafe.Sizeof(systemPowerStatus{}) != 12 || unsafe.Sizeof(lastInputInfo{}) != 8 {
		t.Fatal("Windows power/input ABI changed")
	}
	for _, test := range []struct {
		now, last   uint32
		known, idle bool
	}{{1000, 900, true, false}, {300100, 100, true, true}, {1000, 0xfffffff0, true, false}, {100, 101, false, false}, {1 << 31, 0, false, false}} {
		known, idle := windowsActivity(test.now, test.last)
		if known != test.known || idle != test.idle {
			t.Fatal(test, known, idle)
		}
	}
}

func TestWindowsNativePowerAndLastInputReadWithoutChangingState(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	state := readNativeState(ctx)
	// Native unknown facts are legitimate (for example a service session or an
	// unavailable battery controller), and cannot grant an allowance.
	if (!state.PowerKnown || !state.ActivityKnown) && allowsKeepalive(state, time.Now(), time.Now()) {
		t.Fatal("native unknown state enabled keepalive")
	}
	t.Logf("actual Windows power/input state: %+v", state)
	closed, stop := context.WithCancel(t.Context())
	stop()
	if readNativeState(closed) != (State{}) {
		t.Fatal("canceled native probe read state")
	}
}
