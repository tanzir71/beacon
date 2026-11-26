package delivery

// MaxBodyBytes bounds decoded UTF-8 message text at every input boundary.
// Encrypted packets and JSON requests have separate, larger framing limits.
const MaxBodyBytes = 4096
