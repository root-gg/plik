package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/root-gg/utils"

	"github.com/root-gg/plik/client/archive"
	"github.com/root-gg/plik/client/crypto"
	"github.com/root-gg/plik/client/crypto/age"
	"github.com/root-gg/plik/plik"
	"github.com/root-gg/plik/server/common"
)

// PlikCLI holds the CLI runtime state, encapsulating what was
// previously scattered across package-level variables.
type PlikCLI struct {
	Config         *CliConfig
	ArchiveBackend archive.Backend
	CryptoBackend  crypto.Backend
	Stdout         io.Writer // Output writer (default: os.Stdout)
	Stderr         io.Writer // Error/diagnostic writer (default: os.Stderr)
}

// NewPlikCLI creates a new CLI instance from the config.
func NewPlikCLI(config *CliConfig) *PlikCLI {
	return &PlikCLI{
		Config: config,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
}

// Run executes the main upload flow.
func (cli *PlikCLI) Run(client *plik.Client) error {

	if cli.Config.Debug {
		cli.errorf("Configuration : \n")
		cli.errorf("%s\n", utils.Sdump(cli.Config))
	}

	upload := client.NewUpload()

	if len(cli.Config.filePaths) == 0 {
		if cli.Config.DisableStdin {
			return fmt.Errorf("stdin is disabled by default, use the --stdin flag to override")
		}
		upload.AddFileFromReader("STDIN", bufio.NewReader(os.Stdin))
	} else {
		if cli.Config.Archive {
			var err error
			cli.ArchiveBackend, err = archive.NewArchiveBackend(cli.Config.ArchiveMethod, cli.Config.ArchiveOptions)
			if err != nil {
				return fmt.Errorf("unable to initialize archive backend: %w", err)
			}

			reader, err := cli.ArchiveBackend.Archive(cli.Config.filePaths)
			if err != nil {
				return fmt.Errorf("unable to create archive: %w", err)
			}

			filename := cli.ArchiveBackend.GetFileName(cli.Config.filePaths)
			upload.AddFileFromReader(filename, reader)
		} else {
			for _, path := range cli.Config.filePaths {
				_, err := upload.AddFileFromPath(path)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
			}
		}
	}

	if cli.Config.filenameOverride != "" {
		if len(upload.Files()) != 1 {
			return fmt.Errorf("can't override filename if more than one file to upload")
		}
		upload.Files()[0].Name = cli.Config.filenameOverride
	}

	// Initialize crypto backend
	if cli.Config.Secure {
		if cli.Config.SecureMethod == "openssl" {
			cli.errorf("\nWARNING: The %q encryption backend is deprecated.\n", cli.Config.SecureMethod)
			cli.errorf("You can switch to \"age\" by setting SecureMethod = \"age\" in %s\n\n", cli.Config.ConfigPath)
		}

		var err error
		if cli.Config.SecureOptions["Passphrase"] == "-" {
			cli.Config.SecureOptions["Passphrase"], err = cli.Config.askSecret("passphrase")
			if err != nil {
				return err
			}
		}
		cli.CryptoBackend, err = crypto.NewCryptoBackend(cli.Config.SecureMethod, cli.Config.SecureOptions, cli.Config.Yes, cli.Stderr)
		if err != nil {
			return fmt.Errorf("unable to initialize crypto backend: %w", err)
		}

		// Set E2EE metadata on the upload when using age backend with passphrase mode.
		// Recipient mode (--recipient or .plikrc) is not webapp-compatible — the webapp can't
		// ask for the private key, so we don't flag the upload as E2EE.
		if backend, ok := cli.CryptoBackend.(*age.Backend); ok && backend.Config.Recipient == "" {
			upload.E2EE = "age"
		}
	}

	// Initialize progress bar display
	var progress *Progress
	if !cli.Config.Quiet && !cli.Config.Debug {
		progress = NewProgress(upload.Files())
	}

	// Wrap file readers with crypto and progress
	for _, file := range upload.Files() {
		if cli.Config.Secure {
			file.WrapReader(func(fileReader io.ReadCloser) io.ReadCloser {
				reader, err := cli.CryptoBackend.Encrypt(fileReader)
				if err != nil {
					// TODO: WrapReader's callback signature (func(io.ReadCloser) io.ReadCloser)
					// does not allow returning an error. Refactor the plik library's WrapReader
					// API to support error propagation and remove this os.Exit.
					cli.errorf("Unable to encrypt file: %s", err)
					os.Exit(1)
				}
				return io.NopCloser(reader)
			})
		}

		if !cli.Config.Quiet && !cli.Config.Debug {
			progress.register(file)
		}
	}

	// Create upload on server
	err := upload.Create()
	if err != nil {
		return fmt.Errorf("unable to create upload: %w", err)
	}

	// Mon, 02 Jan 2006 15:04:05 MST
	creationDate := upload.Metadata().CreatedAt.Format(time.RFC1123)

	// Display upload url
	cli.printf("Upload successfully created at %s : \n", creationDate)

	uploadURL, err := upload.GetURL()
	if err != nil {
		return fmt.Errorf("unable to get upload url: %w", err)
	}

	cli.printf("    %s\n\n", uploadURL)

	if cli.Config.Stream && !cli.Config.Debug {
		for _, file := range upload.Files() {
			cmd, err := cli.getFileCommand(file)
			if err != nil {
				cli.errorf("Unable to get download command for file %s : %s\n", file.Name, err)
				continue
			}
			cli.errorf("%s\n", cmd)
		}
		cli.printf("\n")
	}

	if !cli.Config.Quiet && !cli.Config.Debug {
		// Nothing should be printed between this and progress.Stop()
		progress.start()
	}

	// Upload files
	uploadErr := upload.Upload()

	if !cli.Config.Quiet && !cli.Config.Debug {
		// Finalize the progress bar display
		progress.stop()
	}

	// JSON output mode
	if cli.Config.JSON {
		data, err := json.MarshalIndent(upload.WithURL(), "", "  ")
		if err != nil {
			return fmt.Errorf("unable to marshal upload metadata: %w", err)
		}
		cli.printAlways("%s\n", string(data))
		return uploadErr
	}

	// Display download commands
	if !cli.Config.Stream {
		var commands []string
		for _, file := range upload.Files() {
			// Skip files that failed to upload
			if file.Error() != nil {
				continue
			}
			if cli.Config.Quiet {
				URL, err := file.GetURL()
				if err != nil {
					cli.errorf("Unable to get download command for file %s : %s\n", file.Name, err)
					continue
				}
				commands = append(commands, URL.String())
			} else {
				cmd, err := cli.getFileCommand(file)
				if err != nil {
					cli.errorf("Unable to get download command for file %s : %s\n", file.Name, err)
					continue
				}
				commands = append(commands, cmd)
			}
		}
		if len(commands) > 0 {
			cli.printf("\nCommands : \n")
			for _, cmd := range commands {
				cli.printAlways("%s\n", cmd)
			}
		}
	} else {
		cli.printf("\n")
	}

	return uploadErr
}

func (cli *PlikCLI) info(client *plik.Client) error {
	cli.printAlways("Plik client version : %s\n\n", common.GetBuildInfo())

	cli.printAlways("Plik server url : %s\n", cli.Config.URL)

	serverBuildInfo, err := client.GetServerVersion()
	if err != nil {
		return fmt.Errorf("Plik server unreachable : %s", err)
	}

	cli.printAlways("Plik server version : %s\n", serverBuildInfo)

	serverConfig, err := client.GetServerConfig()
	if err != nil {
		return fmt.Errorf("Plik server unreachable : %s", err)
	}

	cli.printAlways("\nPlik server configuration :\n")
	cli.printAlways("%s", serverConfig.String())

	// Profile information (at the end for readability)
	if len(cli.Config.ActiveProfiles) > 0 || len(cli.Config.AvailableProfiles) > 0 {
		cli.printAlways("\n")
	}
	if len(cli.Config.ActiveProfiles) > 0 {
		label := "Active profile"
		if len(cli.Config.ActiveProfiles) > 1 {
			label = "Active profiles"
		}
		cli.printAlways("%s : %s\n", label, strings.Join(cli.Config.ActiveProfiles, ", "))
	}
	if len(cli.Config.AvailableProfiles) > 0 {
		cli.printAlways("Available profiles : %s\n", strings.Join(cli.Config.AvailableProfiles, ", "))
	}

	return nil
}

func (cli *PlikCLI) getFileCommand(file *plik.File) (command string, err error) {
	login := cli.Config.Login
	if login == "" {
		login = "plik"
	}

	// Step one - Downloading file, curl and wget ask for the password
	switch cli.Config.DownloadBinary {
	case "wget":
		command += "wget -q -O-"
		if cli.Config.Password != "" {
			command += " --user " + common.ShellQuote(login) + " --ask-password"
		}
	case "curl":
		command += "curl -s"
		if cli.Config.Password != "" {
			command += " -u " + common.ShellQuote(login)
		}
	default:
		command += cli.Config.DownloadBinary
	}

	URL, err := file.GetURL()
	if err != nil {
		return "", err
	}
	// The server chooses this link: it could be an option of curl, and a query can contain any quote
	if !webURLRe.MatchString(URL.String()) || URL.RawQuery != "" {
		return "", fmt.Errorf("invalid download link %q", URL)
	}
	// Not shellQuote, cmd.exe only knows double quotes. String() has escaped the other characters that a shell reads
	escape := strings.NewReplacer(`"`, "%22", "$", "%24", "!", "%21")
	command += fmt.Sprintf(` "%s"`, escape.Replace(URL.String()))

	// If Ssl
	if cli.Config.Secure {
		command += fmt.Sprintf(" | %s", cli.CryptoBackend.Comments())
	}

	// zip can't extract from a pipe, and piped data is never archived
	if cli.ArchiveBackend != nil && cli.Config.ArchiveMethod != "zip" {
		command += fmt.Sprintf(" | %s", cli.ArchiveBackend.Comments())
	} else {
		command += " > " + common.ShellQuote(file.Name)
	}

	return
}

func (cli *PlikCLI) printf(format string, args ...any) {
	if !cli.Config.Quiet {
		fmt.Fprintf(cli.Stdout, format, args...)
	}
}

func (cli *PlikCLI) errorf(format string, args ...any) {
	fmt.Fprintf(cli.Stderr, format, args...)
}

// printAlways prints the result on stdout, even in quiet mode.
// Questions and messages go to stderr, e.g. for url=$(plik -q file)
func (cli *PlikCLI) printAlways(format string, args ...any) {
	fmt.Fprintf(cli.Stdout, format, args...)
}
