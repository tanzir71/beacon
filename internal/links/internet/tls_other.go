//go:build !windows && !darwin

package internet

import (
	"context"
	"crypto/tls"
)

func platformTLSConfig(_ context.Context, config *tls.Config, _ *tlsWorkspace) (*tls.Config, error) {
	roots, err := offlineSystemRoots()
	if err != nil {
		return nil, err
	}
	config.RootCAs = roots
	return config, nil
}
