package crypto

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

// Passphrase = 12345678 in .plikrc, without quotes
func TestNewCryptoBackend_PassphraseWithoutQuotes(t *testing.T) {
	for _, name := range []string{"age", "openssl"} {
		_, err := NewCryptoBackend(name, map[string]any{"Passphrase": int64(12345678)}, false, io.Discard)
		require.ErrorContains(t, err, "the Passphrase of .plikrc must be between quotes")
	}
}
