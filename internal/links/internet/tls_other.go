//go:build !windows

package internet

import "crypto/tls"

func platformTLSConfig(config *tls.Config) (*tls.Config, error) {
	roots, err := offlineSystemRoots()
	if err != nil {
		return nil, err
	}
	config.RootCAs = roots
	return config, nil
}
