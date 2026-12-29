package crypto

import (
	"errors"
	"io"

	agebackend "github.com/root-gg/plik/client/crypto/age"
	"github.com/root-gg/plik/client/crypto/openssl"
)

// Backend interface describe methods that the different
// types of crypto backend must implement to work.
type Backend interface {
	Encrypt(in io.Reader) (out io.Reader, err error)
	Comments() string
}

// NewCryptoBackend creates the encryption backend, "age" or "openssl", with the SecureOptions of the configuration.
//
//   - yes: don't ask before using keys that someone on the network could have replaced
//   - stderr: to print the generated passphrase and the warnings
func NewCryptoBackend(name string, options map[string]any, yes bool, stderr io.Writer) (backend Backend, err error) {
	// Passphrase = 12345678 in .plikrc, without quotes, would encrypt with a single character
	if passphrase, found := options["Passphrase"]; found {
		if _, ok := passphrase.(string); !ok {
			return nil, errors.New("the Passphrase of .plikrc must be between quotes")
		}
	}

	switch name {
	case "openssl":
		backend, err = openssl.NewOpenSSLBackend(options, stderr)
	case "pgp":
		err = errors.New("the pgp backend was removed in Plik 1.5, use age instead. Recipient must change too, to an SSH or age key like @github_user")
	case "age":
		backend, err = agebackend.NewAgeBackend(options, yes, stderr)
	default:
		err = errors.New("Invalid crypto backend")
	}
	return
}
