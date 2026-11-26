package internet

import (
	"crypto/tls"
	"crypto/x509"
)

func verifiedTLSConfig(host string, roots *x509.CertPool) (*tls.Config, error) {
	config := &tls.Config{MinVersion: tls.VersionTLS13, ServerName: host, NextProtos: []string{"http/1.1"}}
	if roots != nil {
		config.RootCAs = roots
		return config, nil
	}
	return platformTLSConfig(config)
}
