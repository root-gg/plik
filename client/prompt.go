package main

import (
	"fmt"
	"os"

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
	_, err = fmt.Scanln(&secret)
	if err != nil {
		return "", fmt.Errorf("unable to get %s : %w", name, err)
	}
	return secret, nil
}
