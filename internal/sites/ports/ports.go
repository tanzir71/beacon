// Package ports acquires HTTP listeners by probing the configured fallback ladder.
package ports

import (
	"context"
	"net"
	"strconv"

	"github.com/tanzir71/beacon/internal/i18n"
)

var fallbackLadder = []int{80, 8080, 8000, 8888, 3000, 0}

// Selection describes the listener chosen by the probe.
type Selection struct {
	Port      int
	Attempted []int
	Fallback  bool
	Message   string
	Copy      i18n.Copy
}

// Acquire probes real TCP listeners, preferring a previously persisted port
// when supplied and otherwise following the product fallback ladder.
func Acquire(ctx context.Context, bind string, preferred int) (net.Listener, Selection, error) {
	candidates := make([]int, 0, len(fallbackLadder)+1)
	if preferred > 0 {
		candidates = append(candidates, preferred)
	}
	for _, candidate := range fallbackLadder {
		if candidate != preferred {
			candidates = append(candidates, candidate)
		}
	}

	var attempts []int
	var failures []error
	var listenConfig net.ListenConfig
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		attempts = append(attempts, candidate)
		address := net.JoinHostPort(bind, strconv.Itoa(candidate))
		listener, err := listenConfig.Listen(ctx, "tcp", address)
		if err != nil {
			failures = append(failures, i18n.Errorf("platform.errorContext", address, err))
			continue
		}
		_, portText, err := net.SplitHostPort(listener.Addr().String())
		if err != nil {
			_ = listener.Close()
			failures = append(failures, i18n.Errorf("platform.errorReadSelectedListener", listener.Addr(), err))
			continue
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			_ = listener.Close()
			failures = append(failures, i18n.Errorf("platform.errorReadSelectedPort", portText, err))
			continue
		}
		selection := Selection{Port: port, Attempted: attempts}
		switch {
		case preferred == 0 && port != 80:
			selection.Fallback = true
			notice := i18n.NewNotice("notice.port80Fallback", strconv.Itoa(port))
			selection.Message, selection.Copy = notice.Message, notice.Copy
		case preferred > 0 && port != preferred:
			selection.Fallback = true
			notice := i18n.NewNotice("notice.portFallback", strconv.Itoa(preferred), strconv.Itoa(port))
			selection.Message, selection.Copy = notice.Message, notice.Copy
		}
		return listener, selection, nil
	}
	return nil, Selection{Attempted: attempts}, i18n.Errorf("platform.errorNoHTTPPortWasAvailable", i18n.Join(failures...))
}
