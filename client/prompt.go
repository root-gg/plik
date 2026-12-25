package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/root-gg/plik/server/common"
)

// stdinIsTerminal checks if somebody can answer a question
func stdinIsTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// askConfirmation prompts the user for confirmation.
// When --yes is set, it returns defaultValue immediately without prompting.
func (cli *PlikCLI) askConfirmation(defaultValue bool) (bool, error) {
	if cli.Config.Yes {
		return defaultValue, nil
	}
	return common.AskConfirmation(defaultValue)
}

// askSecret asks for a password, a token or a passphrase
func (config *CliConfig) askSecret(name string) (secret string, err error) {
	if len(config.filePaths) == 0 && !stdinIsTerminal() {
		// The answer would be the first line of the data to upload
		return "", fmt.Errorf("can't ask for a %s without a terminal, use --%s", name, name)
	}

	fmt.Fprintf(os.Stderr, "Please enter a %s : ", name)
	secret, err = readSecret()
	if err != nil {
		return "", fmt.Errorf("unable to get %s : %w", name, err)
	}
	return secret, nil
}

// readSecret reads a line, the terminal doesn't show it
func readSecret() (secret string, err error) {
	var line []byte
	if stdinIsTerminal() {
		line, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr) // The end of the line isn't shown either
	} else {
		line, err = readLine(os.Stdin)
	}
	secret = strings.TrimSpace(string(line))
	if err == nil && secret == "" {
		err = errors.New("nothing was entered")
	}
	return secret, err
}

// readLine reads one byte at a time, to leave the next lines to the next questions
func readLine(r io.Reader) (line []byte, err error) {
	b := make([]byte, 1)
	for {
		_, err = r.Read(b)
		if err == io.EOF && len(line) > 0 {
			return line, nil
		}
		if err != nil || b[0] == '\n' {
			return line, err
		}
		line = append(line, b[0])
	}
}
