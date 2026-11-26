//go:build linux

package activity

import "context"

func linuxBoolean(ctx context.Context, service, object, iface, property string) (bool, bool) {
	// Explicit local address bypasses DBUS_* environment redirection. Get is a
	// read-only Properties method; these flags prohibit activation and prompts.
	wire, err := runNativeQuery(ctx, "/usr/bin/busctl", "--address=unix:path=/run/dbus/system_bus_socket", "--auto-start=no", "--allow-interactive-authorization=no", "--timeout=1s", "call", service, object, "org.freedesktop.DBus.Properties", "Get", "ss", iface, property)
	if err != nil {
		return false, false
	}
	return parseBusBoolean(wire)
}

func readNativeState(ctx context.Context) State {
	var result State
	result.OnBattery, result.PowerKnown = linuxBoolean(ctx, "org.freedesktop.UPower", "/org/freedesktop/UPower", "org.freedesktop.UPower", "OnBattery")
	result.Idle, result.ActivityKnown = linuxBoolean(ctx, "org.freedesktop.login1", "/org/freedesktop/login1", "org.freedesktop.login1.Manager", "IdleHint")
	if ctx.Err() != nil {
		return State{}
	}
	return result
}
