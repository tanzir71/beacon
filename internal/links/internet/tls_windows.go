//go:build windows

package internet

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/tanzir71/beacon/internal/links/policy"
)

// Microsoft separates chain URL retrieval, root auto-update, AIA and revocation
// retrieval controls. Set all four, without ignoring any certificate error.
const windowsOfflineChainFlags uint32 = 0x00000004 | 0x00000100 | 0x00002000 | 0x80000000

func platformTLSConfig(_ context.Context, config *tls.Config, _ *tlsWorkspace) (*tls.Config, error) {
	// #nosec G402 -- The default Windows verifier may perform unguarded issuer
	// downloads. The mandatory callback below replaces it with full hostname,
	// native trust/server-auth/expiry and Go chain-signature verification using
	// cache-only OS APIs. No option can omit this callback or ignore an error.
	config.InsecureSkipVerify = true
	host := config.ServerName
	config.VerifyConnection = func(state tls.ConnectionState) error {
		return verifyWindowsChain(host, state.PeerCertificates, 0)
	}
	return config, nil
}

func verifyWindowsChain(host string, certificates []*x509.Certificate, engine windows.Handle) error {
	limits := policy.Internet()
	if host == "" || len(certificates) == 0 || len(certificates) > limits.TLSCertificates {
		return ErrAdmission
	}
	total := 0
	for _, cert := range certificates {
		if cert == nil || len(cert.Raw) == 0 || len(cert.Raw) > limits.TLSCertificateBytes || len(cert.UnhandledCriticalExtensions) != 0 {
			return ErrAdmission
		}
		total += len(cert.Raw)
		if total > limits.TLSCertificateBytes {
			return ErrAdmission
		}
	}
	if err := certificates[0].VerifyHostname(host); err != nil {
		return err
	}
	store, err := windows.CertOpenStore(windows.CERT_STORE_PROV_MEMORY, 0, 0, 0, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CertCloseStore(store, 0) }()
	var leaf *windows.CertContext
	defer func() {
		if leaf != nil {
			_ = windows.CertFreeCertificateContext(leaf)
		}
	}()
	for index, cert := range certificates {
		ctx, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING, &cert.Raw[0], uint32(len(cert.Raw))) // #nosec G115 -- capped at 64 KiB above.
		if err != nil {
			return err
		}
		var saved *windows.CertContext
		err = windows.CertAddCertificateContextToStore(store, ctx, windows.CERT_STORE_ADD_ALWAYS, &saved)
		_ = windows.CertFreeCertificateContext(ctx)
		if err != nil {
			return err
		}
		if index == 0 {
			leaf = saved
		} else {
			_ = windows.CertFreeCertificateContext(saved)
		}
	}
	if leaf == nil {
		return ErrAdmission
	}
	serverAuth, err := windows.BytePtrFromString("1.3.6.1.5.5.7.3.1")
	if err != nil {
		return err
	}
	para := windows.CertChainPara{}
	para.Size = uint32(unsafe.Sizeof(para))
	para.RequestedUsage.Usage.Length = 1
	para.RequestedUsage.Usage.UsageIdentifiers = &serverAuth
	var chain *windows.CertChainContext
	if err := windows.CertGetCertificateChain(engine, leaf, nil, store, &para, windowsOfflineChainFlags, 0, &chain); err != nil {
		return err
	}
	if chain == nil {
		return ErrAdmission
	}
	defer windows.CertFreeCertificateChain(chain)
	if chain.TrustStatus.ErrorStatus != windows.CERT_TRUST_NO_ERROR {
		return ErrAdmission
	}
	name, err := windows.UTF16PtrFromString(host)
	if err != nil {
		return err
	}
	ssl := windows.SSLExtraCertChainPolicyPara{AuthType: windows.AUTHTYPE_SERVER, ServerName: name}
	ssl.Size = uint32(unsafe.Sizeof(ssl))
	parameters := windows.CertChainPolicyPara{ExtraPolicyPara: windows.Pointer(unsafe.Pointer(&ssl))} // #nosec G103 -- documented synchronous Windows SSL policy ABI; ssl remains live for the call.
	parameters.Size = uint32(unsafe.Sizeof(parameters))
	status := windows.CertChainPolicyStatus{}
	status.Size = uint32(unsafe.Sizeof(status))
	if err := windows.CertVerifyCertificateChainPolicy(windows.CERT_CHAIN_POLICY_SSL, chain, &parameters, &status); err != nil {
		return err
	}
	if status.Error != 0 {
		return ErrAdmission
	}
	return checkWindowsChainSignatures(chain, certificates[0])
}

// Re-parse the OS-selected chain with bounded copies and verify signatures using
// Go's standard library, retaining its ECDSA/custom-curve protection as well.
func checkWindowsChainSignatures(chain *windows.CertChainContext, leaf *x509.Certificate) error {
	limits := policy.Internet()
	if chain.ChainCount == 0 || int(chain.ChainCount) > limits.TLSCertificates || chain.Chains == nil {
		return ErrAdmission
	}
	chains := unsafe.Slice(chain.Chains, chain.ChainCount) // #nosec G103 -- non-nil OS-owned chain, count checked against the fixed certificate cap immediately above.
	selected := chains[len(chains)-1]
	if selected == nil || selected.Elements == nil || selected.NumElements == 0 || int(selected.NumElements) > limits.TLSCertificates {
		return ErrAdmission
	}
	elements := unsafe.Slice(selected.Elements, selected.NumElements) // #nosec G103 -- OS-owned element array, checked non-nil and bounded by TLSCertificates above.
	certificates := make([]*x509.Certificate, 0, len(elements))
	total := 0
	for _, element := range elements {
		if element == nil || element.CertContext == nil {
			return ErrAdmission
		}
		ctx := element.CertContext
		if ctx.EncodedCert == nil || ctx.Length == 0 || int64(ctx.Length) > int64(limits.TLSCertificateBytes) {
			return ErrAdmission
		}
		total += int(ctx.Length)
		if total > limits.TLSCertificateBytes {
			return ErrAdmission
		}
		cert, err := x509.ParseCertificate(bytes.Clone(unsafe.Slice(ctx.EncodedCert, ctx.Length))) // #nosec G103 -- OS-owned DER, non-nil/per-cert/aggregate 64 KiB bounds checked before copying.
		if err != nil {
			return err
		}
		certificates = append(certificates, cert)
	}
	if !bytes.Equal(certificates[0].Raw, leaf.Raw) {
		return ErrAdmission
	}
	for index := 0; index+1 < len(certificates); index++ {
		if err := certificates[index].CheckSignatureFrom(certificates[index+1]); err != nil {
			return err
		}
	}
	return nil
}
