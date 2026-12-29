# Architecture — Go Library (`plik/`)

> How the Go client of the Plik API works inside, and the end-to-end tests of the server that use it. To use the library, see [Go Library](https://root-gg.github.io/plik/reference/go-library). For the whole system, see the root [ARCHITECTURE.md](../ARCHITECTURE.md).

---

## Design

The library is public: other programs use it. **Don't remove or rename what it exports.** It uses the types of `server/common` for the messages of the API, and no other package of the server.

A `Client` creates `Upload`s, an `Upload` has `File`s. Almost all the requests are in `internal.go`.

- **Options**: `UploadParams` is in `Client` and in `Upload`. `client.NewUpload()` copies the ones of the client, then the upload can change them. The MCP server of the command line client also uses `UploadParams` as the description of its tools: a new field appears there, unless it has `json:"-"`. Also add it to `Apply()`, `getParams()` and `newUploadFromMetadata()`, or it's silently ignored.
- **Order**: `Upload.Upload()` creates the upload if needed, then sends all the files at the same time. Add the files of a stream before `Create()`: sending a stream waits for its download, so its link must be known before.
- **Once only**: `Create()` and `File.Upload()` do their work once. Another call, even at the same time, waits for the first one and returns the same error. A failed file can't be sent again: its content has already been read.
- **Which file is which**: the files of the server are matched by `Reference`, a number chosen by the library, not by name.
- **Links**: `File.GetURL()` uses the `DownloadURL` of the server, else its `DownloadDomain` (servers before 1.4.2), else the address of the client.

Three fields look alike:

| Field | Header | Use |
|-------|--------|-----|
| `Token` | `X-PlikToken` | API token of a user |
| `Login`, `Password` | `Authorization` | Protect the upload, or open a protected one. **Not the account of a user** |
| `UploadToken`, in the metadata of the upload | `X-UploadToken` | Manage this upload |

`Upload.GetAdminURL()` returns a link with the upload token: whoever has it controls the upload.

---

## E2E Test Suite

The `z*_e2e_*_test.go` files start a real server in the test process, and use it through the library. They test the whole API as a client sees it. The `z` in their name runs them after the unit tests.

`newPlikServerAndClient()` gives each test its own server, with its own configuration:

```go
ps, pc := newPlikServerAndClient()
defer shutdown(ps)

ps.GetConfig().MaxFileSize = 10

err := startWithClient(ps, pc)
```

- **The data and the metadata are shared by all the tests, and not deleted between them.** A test must not expect an empty server, nor count all the uploads.
- The server listens on port 8080, which must be free. `startWithClient()` starts it and gives its address to the client.
- The cleaning is off, so that it doesn't delete the files of a test.
- To test what happens during an upload, use `LockedReader`: it blocks until `Unleash()`.

By default the files stay in memory, and the metadata goes in SQLite, in `/tmp/plik.test.db`. **Two runs at the same time on a computer break each other**: they share this database and port 8080. To use something else:

```bash
# Files in a temporary folder
data_backend=file go test ./plik

# Storage and database of this configuration. The database is erased first
PLIKD_CONFIG=/path/to/plikd.cfg go test ./plik
```

[testing/ARCHITECTURE.md](../testing/ARCHITECTURE.md) runs these tests with real databases, storage and login provider. The OIDC tests are skipped without a provider.
