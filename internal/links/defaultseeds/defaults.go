// Package defaultseeds owns compiled public relay data. Only an owner-approved,
// SDK-signed document may be installed here as publisher authority.
package defaultseeds

import (
	"bytes"
	_ "embed"
)

//go:embed internet.json
var document []byte

// Document returns a private copy. No file, environment or network override is
// accepted by the application root for this compiled authority.
func Document() []byte { return bytes.Clone(document) }
