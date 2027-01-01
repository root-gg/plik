# Architecture — CLI Client (`client/`)

> How the `plik` command works inside, and what not to break. For the options and `.plikrc`, see the [CLI Client](https://root-gg.github.io/plik/features/cli-client) page. For the whole system, see the root [ARCHITECTURE.md](../ARCHITECTURE.md).

---

## An Upload

`main()` in `plik.go` reads the options and the configuration, then runs `--mcp`, `--info`, `--update`, `--login` or `--update-plikrc`, or an upload. Only `--version` and `--help` work without the configuration.

`PlikCLI.Run()` in `app.go` does the upload with the [Go library](../plik/ARCHITECTURE.md):

1. Add the files, the standard input, or an archive of the files. A directory is always archived.
2. Wrap each file: encryption, then progress bar. The bar counts what is really sent.
3. Create the upload and print its link.
4. Send the files, then print the download commands, or the JSON.

- A stream waits for its download: its commands are printed before step 4.
- When a file fails, the others are still sent. Its command isn't printed, and the exit code is 1.

### Standard Output

With `--quiet` and `--json`, the standard output only has the links or the JSON, for scripts. With `--mcp`, it only has the protocol. **Everything else that these modes can print must go to the standard error**: warnings, errors, passphrases, questions.

- `cli.printf()` prints on the standard output, except with `--quiet` or `--json`.
- `cli.printAlways()` always prints on the standard output: use it for the result only.
- `askConfirmation()` and `askSecret()` ask the questions, on the standard error. With `url=$(plik file)`, nobody would see a question on the standard output, and the command would wait forever.
- `cli.errorf()` prints on the standard error. The encryption packages don't have the `cli`: they write to the writer that `NewCryptoBackend()` gets.

### Download Commands

People paste these commands in a shell, and the name of a file can come from someone else: names, logins and passphrases must go through `common.ShellQuote`. The link is in double quotes, the only ones that `cmd.exe` knows.

The password of the upload is never in the command: `curl` and `wget` ask for it. With `openssl`, the command has the passphrase.

---

## Configuration (`config.go`)

From the strongest to the weakest:

1. The options of the command line.
2. The [profiles](https://root-gg.github.io/plik/features/cli-client#profiles), the last one first. They are chosen with `-P`, else with `PLIK_PROFILE`, else with `DefaultProfile`.
3. The top of `.plikrc`.
4. The defaults of `NewUploadConfig()`.

Only one file is read: `$PLIKRC`, else `~/.plikrc`, else `/etc/plik/plikrc`.

`LoadConfig()` reads the file and its profiles, then `UnmarshalArgs()` adds the options of the command line. The rest of the client only reads the resulting `CliConfig`, for example `--passphrase` in `SecureOptions["Passphrase"]`.

- **A token must never go to another server.** A profile with a `URL` must have a `Token`, even empty. `setServer()` is used for such a profile and for `--server`: it clears `Token`, `AutoUpdate` and `Insecure`, which were meant for the previous server.
- A profile can set an empty value, such as `Token = ""`. `isDefinedInProfile()` tells it from a missing one. Don't compare with `""` or `0` to merge a profile.

To add a setting:

1. Add it to `CliConfig` and to `writeConfig()`. This function writes the new files, `--update-plikrc` and the template. A setting missing there is lost when the file is written again. In TOML, simple values come before the tables. An upload option also goes in `NewClient()`, and in `UnmarshalArgs()` if it has a command line option.
2. Run `make test`. It updates the template `client/.plikrc`: commit it, or the CI fails.
3. Run `make docs`, and commit `docs/features/cli-client.md`, which has a copy of the template and of `plik --help`.

In the help text of `plik.go`, use spaces: docopt doesn't understand tabs.

### First Run

Without a configuration file, the client asks for the address of the server and writes `~/.plikrc`. With `--quiet`, `--yes` or `--server`, it doesn't ask, and uses the defaults.

**Piped data must never answer a question.** With `cat data.csv | plik`, the first line of the file would be the answer. So the first run and `askSecret()` stop with an error. The automatic update is skipped without a terminal, unless `--yes` is set.

---

## Login (`login.go`)

`plik --login` gets an API token for the user: see [Access](../ARCHITECTURE.md#access) for the principle.

- **Only an `http` or `https` link of the server is opened.** With another one, such as `C:\evil.exe`, the system could run a program.
- The link of the server is used only if it has a `PlikDomain`. Otherwise the server only knows its internal address, and the client uses the one of `.plikrc`.
- The client asks for the token every 2 seconds. A network error or an error 5xx doesn't stop it, an error 4xx does.
- `saveToken()` only changes the line of the token, so that the user keeps their comments. It writes in `$PLIKRC` or `~/.plikrc`, never in `/etc/plik/plikrc`, which the users of the computer share. The settings of that file are copied to `~/.plikrc` with the token.
- `--login` writes in one profile, so it refuses several profiles. It also refuses `--server`: the token would be saved for the server of `.plikrc`.

## Update (`update.go`)

The client downloads its new version from its server, and replaces itself. **So the server can run any program on the computer of the user.** That's why:

- `AutoUpdate` is not inherited by a profile for another server, nor used with `--server`.
- `--insecure` turns off the automatic update: anyone on the network could answer.

The MD5 sum only detects a broken download: it comes from the same server.

---

## Archives and Encryption

`archive/` and `crypto/` each have an interface and its implementations. `tar`, `zip` and `openssl` run the program of the system, found by `common.LookupBinary()`. `age` is a Go library.

- They write in a pipe while the file is sent. **An error must close the pipe with `CloseWithError`.** Otherwise the server gets a truncated file, and the upload looks fine.
- `openssl` is deprecated: the client prints a warning.

With `age`:

- With a passphrase, the upload has `E2EE = "age"`: the web app asks for the passphrase and decrypts. With a recipient, it doesn't: the web app can't ask for a private key.
- `--recipient` can download keys: from GitHub (`@bob`), from a web address, or from an SSH server. Plain `http` could give the key of an attacker, so the client asks first, and refuses without a terminal, unless `--yes` is set.
- Without passphrase nor recipient, the client generates a passphrase and prints it.

---

## MCP Server (`mcp.go`)

`plik --mcp` lets an AI assistant upload files: see [MCP Server](https://root-gg.github.io/plik/features/mcp).

- It reads `.plikrc` again at each call, so that a new token works without a restart. That's why `checkMCPArguments()` refuses the other options of the command line: they would be ignored.
- With `-P`, only this profile can be used, and the assistant can't choose another one. `PLIK_PROFILE` and `DefaultProfile` don't do that.
- **It can't encrypt.** With `Secure = true`, it refuses the upload instead of sending the files in clear.
- `Stream` of `.plikrc` is ignored: the call would wait for a download.
- `Archive` of `.plikrc` is ignored too: the files are sent as they are.

---

## Bash Client

`plik.sh` is a small client for the systems without the binary. It is separate from the Go code, and has its own tests in `plik_bash_test.sh` (`make test-bash-client`).

## Tests

The `z*_e2e_*_test.go` files start a real server in the test process, and run `PlikCLI` on it. They need `tar`, `zip`, `unzip`, `age`, `openssl`, `bzip2` and `curl`: a missing program fails the test.
