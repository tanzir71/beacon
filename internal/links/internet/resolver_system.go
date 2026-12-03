//go:build !windows && !darwin

package internet

import (
	"context"
	"io"
	"net/netip"
	"os"
	"runtime"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func configuredResolvers(ctx context.Context, _ string) ([]netip.AddrPort, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runtime.GOOS != "linux" {
		return nil, ErrAdmission
	}
	file, err := os.Open("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	wire, err := io.ReadAll(io.LimitReader(file, policy.Internet().DNSConfigBytes+1))
	if err != nil {
		return nil, err
	}
	return parseResolvers(wire)
}
