// Package launch opens local product pages in the user's default browser.
package launch

import (
	"context"
	"os/exec"

	"github.com/tanzir71/beacon/internal/i18n"
)

func startAndRelease(name string, arguments ...string) error {
	// #nosec G204 -- callers provide a fixed OS browser launcher and a loopback HTTP URL.
	command := exec.CommandContext(context.Background(), name, arguments...)
	if err := command.Start(); err != nil {
		return i18n.Errorf("platform.errorStartDefaultBrowser", err)
	}
	go func() {
		_ = command.Wait()
	}()
	return nil
}
