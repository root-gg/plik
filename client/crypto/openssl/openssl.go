package openssl

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/root-gg/plik/server/common"
)

// Backend object
type Backend struct {
	Config *Config
}

// NewOpenSSLBackend creates an OpenSSL crypto backend.
// Without a passphrase, it generates one and prints it on stderr.
func NewOpenSSLBackend(options map[string]any, stderr io.Writer) (ob *Backend, err error) {
	ob = new(Backend)
	ob.Config = NewOpenSSLBackendConfig(options)
	ob.Config.Openssl, err = common.LookupBinary(ob.Config.Openssl, "openssl")
	if err != nil {
		return nil, err
	}

	if ob.Config.Passphrase == "" {
		ob.Config.Passphrase = common.GenerateRandomID(25)
		fmt.Fprintln(stderr, "Passphrase : "+ob.Config.Passphrase)
	}
	return ob, nil
}

// Encrypt implementation for OpenSSL Crypto Backend
func (ob *Backend) Encrypt(in io.Reader) (out io.Reader, err error) {
	passReader, passWriter, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("unable to make pipe: %w", err)
	}
	_, err = passWriter.Write([]byte(ob.Config.Passphrase))
	if err != nil {
		return nil, fmt.Errorf("unable to write to pipe: %w", err)
	}
	err = passWriter.Close()
	if err != nil {
		return nil, fmt.Errorf("unable to close pipe: %w", err)
	}

	out, writer := io.Pipe()

	var args []string
	args = append(args, ob.Config.Cipher)
	args = append(args, "-pass", "fd:3")
	args = append(args, strings.Fields(ob.Config.Options)...)

	go func() {
		var stderr bytes.Buffer
		cmd := exec.Command(ob.Config.Openssl, args...)
		cmd.Stdin = in                                      // fd:0
		cmd.Stdout = writer                                 // fd:1
		cmd.Stderr = &stderr                                // fd:2
		cmd.ExtraFiles = append(cmd.ExtraFiles, passReader) // fd:3
		err := cmd.Start()
		if err != nil {
			_ = writer.CloseWithError(fmt.Errorf("unable to start openssl cmd: %w", err))
			return
		}
		err = cmd.Wait()
		if err != nil {
			if stderr.Len() > 0 {
				_ = writer.CloseWithError(fmt.Errorf("openssl cmd failed: %w: %s", err, stderr.String()))
			} else {
				_ = writer.CloseWithError(fmt.Errorf("openssl cmd failed: %w", err))
			}
			return
		}

		_ = writer.Close()
	}()

	return out, nil
}

// Comments implementation for OpenSSL Crypto Backend
func (ob *Backend) Comments() string {
	return fmt.Sprintf("openssl %s -d -pass %s %s", ob.Config.Cipher, common.ShellQuote("pass:"+ob.Config.Passphrase), ob.Config.Options)
}
