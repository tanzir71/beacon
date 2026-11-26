//go:build windows

package activity

import (
	"context"
	"unsafe"

	"github.com/tanzir71/beacon/internal/links/policy"
	"golang.org/x/sys/windows"
)

type lastInputInfo struct {
	Size uint32
	Tick uint32
}
type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

// Lazy construction does not load a DLL. Reuse these process-lifetime system
// bindings so repeated observations cannot accumulate loader references.
var (
	activityKernel = windows.NewLazySystemDLL("kernel32.dll")
	activityUser   = windows.NewLazySystemDLL("user32.dll")
	activityPower  = activityKernel.NewProc("GetSystemPowerStatus")
	activityInput  = activityUser.NewProc("GetLastInputInfo")
	activityTick   = activityKernel.NewProc("GetTickCount")
)

func windowsActivity(current, last uint32) (known, idle bool) {
	// Both API clocks are DWORD milliseconds. Unsigned subtraction crosses the
	// 49-day wrap; a future/ambiguous input time is not positive activity proof.
	elapsed := current - last
	if elapsed >= 1<<31 {
		return false, false
	}
	return true, int64(elapsed) >= policy.Internet().ActivityIdleMillis
}

func readNativeState(ctx context.Context) State {
	if ctx.Err() != nil {
		return State{}
	}
	if activityPower.Find() != nil || activityInput.Find() != nil || activityTick.Find() != nil {
		return State{}
	}
	var result State
	var power systemPowerStatus
	// #nosec G103 -- the documented fixed 12-byte SYSTEM_POWER_STATUS ABI.
	ok, _, _ := activityPower.Call(uintptr(unsafe.Pointer(&power)))
	if ok != 0 && power.ACLineStatus <= 1 {
		result.PowerKnown = true
		result.OnBattery = power.ACLineStatus == 0
	}
	input := lastInputInfo{Size: uint32(unsafe.Sizeof(lastInputInfo{}))}
	// #nosec G103 -- GetLastInputInfo writes this documented eight-byte ABI.
	ok, _, _ = activityInput.Call(uintptr(unsafe.Pointer(&input)))
	if ok != 0 {
		tick, _, _ := activityTick.Call()
		// #nosec G115 -- GetTickCount's return type is exactly a DWORD.
		result.ActivityKnown, result.Idle = windowsActivity(uint32(tick&0xffffffff), input.Tick)
	}
	if ctx.Err() != nil {
		return State{}
	}
	return result
}
