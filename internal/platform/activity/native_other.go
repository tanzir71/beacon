//go:build !windows && !linux && !darwin

package activity

import "context"

func readNativeState(context.Context) State { return State{} }
