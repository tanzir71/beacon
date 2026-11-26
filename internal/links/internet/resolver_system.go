//go:build !windows

package internet

import (
	"io"
	"net/netip"
	"os"
	"runtime"

	"github.com/tanzir71/beacon/internal/links/policy"
)

func configuredResolvers() ([]netip.AddrPort, error) {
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
