package dashboard

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/tanzir71/beacon/internal/i18n"
)

// CSRFToken is an opaque, immutable random nonce owned by one UI invocation.
// Reuse it for snapshots of that invocation; create a new one on UI restart.
type CSRFToken struct{ value string }

// NewCSRFToken creates a cryptographically random token without persisting it.
func NewCSRFToken() (*CSRFToken, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return nil, i18n.Errorf("service.errorCreateDashboardSecurityToken", err)
	}
	return &CSRFToken{value: hex.EncodeToString(bytes[:])}, nil
}
