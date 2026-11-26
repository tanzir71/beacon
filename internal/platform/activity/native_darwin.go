//go:build darwin

package activity

import "context"

func readNativeState(ctx context.Context) State {
	var result State
	power, err := runNativeQuery(ctx, "/usr/bin/pmset", "-g", "batt")
	if err == nil {
		result.OnBattery, result.PowerKnown = parseDarwinPower(power)
	}
	idle, err := runNativeQuery(ctx, "/usr/sbin/ioreg", "-r", "-c", "IOHIDSystem", "-d", "1", "-l", "-w", "0")
	if err == nil {
		result.Idle, result.ActivityKnown = parseDarwinIdle(idle)
	}
	if ctx.Err() != nil {
		return State{}
	}
	return result
}
