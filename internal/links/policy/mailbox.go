package policy

import "encoding/json"

const (
	MailboxRecipientBytes         = 50_000_000
	MailboxTotalBytes             = 50_000_000
	MailboxEvents                 = 10_000
	MailboxRetentionSeconds int64 = 14 * 24 * 60 * 60
	MailboxPageEvents             = 4
	MailboxPayloadBytes           = 32768
	MailboxPageBytes              = MailboxPayloadBytes + 4096
)

// Acceptance is a durable named storage fact, never recipient delivery.
// Proof is an SDK-signed event binding every field to the mailbox's identity.
type MailboxAcceptance struct {
	Mailbox   string          `json:"mailbox"`
	Event     string          `json:"event"`
	Recipient string          `json:"recipient"`
	StoredAt  int64           `json:"stored_at"`
	ExpiresAt int64           `json:"expires_at"`
	Proof     json.RawMessage `json:"proof"`
}

type MailboxEnvelope struct {
	Acceptance MailboxAcceptance `json:"acceptance"`
	Payload    json.RawMessage   `json:"payload"`
}

type MailboxPage struct {
	Events []MailboxEnvelope `json:"events"`
	Next   string            `json:"next"`
	More   bool              `json:"more"`
}

// MailboxDelete binds cleanup to a durably consumed envelope and its actual
// recipient. A hosted batch never exceeds the unchanged page event bound.
type MailboxDelete struct {
	Recipient string `json:"recipient"`
	Event     string `json:"event"`
}
