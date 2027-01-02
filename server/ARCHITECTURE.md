# Architecture — Server (`server/`)

> How the Plik HTTP server works inside, and what not to break. For the states of a file, the access rules and the limits, see the root [ARCHITECTURE.md](../ARCHITECTURE.md).

---

## Packages

Each package only imports the ones above it in this table.

| Package | Role |
|---------|------|
| `common` | `Upload`, `File`, `User`, `Token`..., configuration, feature flags, cookies. The Go library and the client import it too |
| `data`, `metadata` | Storage of the content of the files, and of everything else |
| `webhook` | The messages to `WebhookURL`, and its answers |
| `context` | The Plik `Context` of a request, the errors, and the rules to create an upload or a file (limits, options, time to live) |
| `middleware`, `handlers` | The code that runs for each request |
| `server` | `PlikServer`: starts everything, declares the routes, runs the cleaning |
| `cmd` | The [commands of `plikd`](https://root-gg.github.io/plik/operations/server-cli): start the server, manage users, tokens and files, import, export |

---

## A Request

All the routes are in `getHTTPHandler` in `server/server.go`. A route has a chain of middlewares and a handler. The middlewares fill the `Context`: user, token, upload, file. The handler reads them there.

| Chain | Who can call it | Routes |
|-------|-----------------|--------|
| `emptyChain` | Everybody | `/health` only: no log, no source IP |
| `stdChain` | Everybody. Adds source IP, log, panic recovery, limit of the body | `/config`, login callbacks |
| `sessionChain` | Everybody, and knows the user from the session cookie | Start of a login, `/version` |
| `tokenChain` | Same, and also accepts an API token | Uploads and files |
| `authenticatedChain` | Users with a session | `/me` |
| `selfOrAdminChain` | The user itself, or an administrator | `/user/{userID}` |
| `adminChain` | Administrators | `/stats`, `/users`, `/uploads` |

`sessionChain` and `tokenChain` accept anonymous requests: the handler, or the `Upload` middleware, decides what they can do. With the other chains, the handler doesn't check the rights again.

To add a route:

- **An API token must not give access to the account.** Only the routes of uploads and files use `tokenChain`.
- `LimitBody` reads the body of a `POST` or `PATCH` before the rights are checked, and refuses it over 1 MiB, except on the paths that receive files. A new path that receives files must be added there, and must limit the size itself.
- With `PlikDomain` and `DownloadDomain`, `RestrictDownloadDomain` only lets the paths of files through on `DownloadDomain`. A new download path must be added to `isFileEndpoint`.
- The web interface is the last route, because it matches everything.
- Add it to the proxy of `webapp/vite.config.js`, and to the [HTTP API reference](https://root-gg.github.io/plik/reference/api).

The order of the middlewares matters:

- `Recover` comes after `Log`, so that a panic is logged as an error 500.
- `CORSPreflight` comes before `Upload`: a preflight request never has the password of the upload.
- `RestrictDownloadDomain` is on the router, not in the chains. The static files have no chain, and must be blocked too.

### Context

`context.Context` is a Plik type, not the one of the Go standard library.

- `context.go` is generated. Change the list of fields in `gen.go`, then run `go run gen.go > context.go` in this folder.
- The getters of what the server always has, such as `GetConfig()`, panic when it's missing. `GetUser()`, `GetToken()`, `GetUpload()`, `GetFile()` and `GetWebhook()` return nil: check it. After `AuthenticatedOnly`, `GetUser()` is never nil.
- When an administrator acts as another user (`X-Plik-Impersonate`, or `/user/{userID}`), `GetUser()` returns that user. **Check the rights with `ctx.IsAdmin()`**, which looks at the user who really sent the request, never with `ctx.GetUser().IsAdmin`. The routes of `adminChain` ignore `X-Plik-Impersonate`, and a request with an API token can't use it.
- Answer an error with `ctx.Fail()` or its helpers, such as `ctx.BadRequest()`. The details of an error 500 are always logged, and only sent to the user in debug mode.
- To cut a download that fails halfway, panic with `http.ErrAbortHandler`. Otherwise the client takes the file for a complete one.

### Source IP

Behind a proxy, `SourceIpHeader` gives the address of the client. Only the last address of this header is used: the client can forge the others.

`UploadWhitelist` is for the anonymous uploads, and for the logins that create a user. It doesn't apply to a user who is logged in.

---

## Access to an Upload

The `Upload` middleware loads the upload, checks its password, and sets `upload.IsAdmin`: true for whoever can change this upload. The handlers must check it, except to read or when the upload is `Removable`.

- The upload token always gives this right. Without it, a request with an API token only has it on the uploads created with this API token, even if the user is an administrator or owns the upload.
- The password isn't asked to an admin of the upload. The unlock cookie replaces it for 24 hours.
- Getting an unlock cookie always takes the password or the upload token. `UnlockPassword` drops the cookies of the request, or a cookie could be renewed forever.
- The files of a protected upload have `Cache-Control: private`, or a CDN could serve them without the password. The short link of a file and the archive have `no-cache`: their links stay the same when the files change.

How the password is asked depends on the caller:

| Caller | Answer |
|--------|--------|
| Browser that opens a direct link | Redirect to the page of the upload, which shows the form, then downloads the file |
| Web app | 401 with `X-Plik-Password: required`, to show its form |
| Others | 401 with HTTP Basic |

Without web interface, or with a `DownloadDomain`, everybody gets HTTP Basic: that domain doesn't get the cookie of the form.

**Never send an `Upload` without `Sanitize()`**: it removes the IP address, the password and the owner. For those who are not admin of the upload, it also removes the upload token and the download counters. Only the lists of uploads don't use it, because they show the user and the token. The webhook puts the owner, the IP address and the counters back: an administrator chose who gets them.

---

## Logins

Google, GitHub and OIDC share their steps in `handlers/login.go`. A provider only has its settings, the profile that it returns, and who can log in. OVH has its own API, and shares the login cookie and the end of the login.

- **A login only works in the browser that started it.** The `plik-login` cookie has the state, the PKCE verifier and the redirect address for 5 minutes. Otherwise the callback link of an attacker would log the victim in to the account of the attacker, who would then get their uploads. For the same reason, the local login refuses a request that the browser says comes from another site.
- Nothing is kept in memory: the callback can reach another server.
- The addresses for the provider use `PlikDomain`. Without it, they use the `Referer` header. A user who starts a login at another address than `PlikDomain` comes back without the cookie: `redirectToLogin` opens the login page at `PlikDomain`, where the next login works.
- The email domains and the GitHub organizations are checked at each login, not only when the user is created.
- A GitHub username or a Google address can change, and be given to someone else later. `GetUserFromProvider` finds the user by the permanent ID of the account, so the name in a user ID can be an old one. `AcceptsProfile` refuses the new owner of the name.
- The signature of the OIDC `id_token` isn't checked, because it comes straight from the provider. Its `sub` must be the one of the user info.
- When OIDC is configured, its provider must answer when Plik starts, or Plik doesn't start.

A user ID is the provider and the name there: `local:{login}`, `google:{email}`, `github:{login}`, `ovh:{nichandle}`, `oidc:{sub}`, or the email for OIDC without `sub`.

### Sessions

The session cookie is a JWT signed with a key of the `settings` table, so all the servers that share the database accept it. There is no list of sessions: `session_digest`, computed from the password and the permanent ID of the user, ends them all when one of the two changes.

An invalid session logs the browser out. A failure of the database must not: the session is still valid.

### CLI Login

`plik --login` uses three routes: `/auth/cli/init` gives a code and a secret, `/auth/cli/approve` needs a session, and `/auth/cli/poll` needs the secret. The code is shown to the user, the secret never is. The API token is given only once, then the row is deleted. A code is valid for 5 minutes.

---

## Files

- **Upload** (`add_file.go`): the content goes through a goroutine that limits the size, finds the content type, and computes the MD5 sum, then to the data backend. The type sent by the client is only used for a stream, and its size only serves to refuse an upload early.
- The total size of the user is checked again after the upload, as the real size is only known then.
- A failed upload goes back to `missing`, so the same file ID can be sent again. Its content is deleted first: after, it could be the one of the next try. A file deleted while it's uploaded takes the same path: nothing else would delete what has just been saved. A server stopped during an upload leaves the file `uploading`.
- **Download** (`get_file.go`): the types that can run code in a browser are replaced, and the security headers are always set. See [Uploaded Files Are Not Trusted](../ARCHITECTURE.md#uploaded-files-are-not-trusted).
- A link to an encrypted file, opened in a browser, goes to the page of the upload: only the web app can decrypt it.
- `BlockBotDownload` refuses the link previews of the messaging apps for one-shot and streamed files: a preview would take the only download.
- `countDownload` decides what is a [download](https://root-gg.github.io/plik/reference/api#download-counters): previews of the web app, bots and `Range` requests are not.

Always build a link with `config.GetFileURL()`, `config.GetDownloadURL()` or `config.GetServerURL()`. They know the domains, `Path` and the short links.

### Cleaning

Deleting an upload only marks it as removed, then the cleaning does the rest. If the data backend fails or the server stops, the next cleaning continues. In this order:

1. Expired uploads are marked as removed, and their files become `removed`.
2. The content of the `removed` files is deleted from the data backend, then they become `deleted`.
3. The uploads marked as removed leave the database, once all their files are `deleted`.
4. Files without an upload, tokens without a user, and expired CLI logins are deleted.

It runs every 5 to 10 minutes. The delay is random, so that several servers don't do it at the same time. `plikd clean` runs it by hand.

After a one-shot download or the deletion of a single file, `deleteFile` deletes the content without waiting for the cleaning.

### Webhook

- **Without `WebhookBlocking`**, the messages wait in memory. One try: a message is lost if it fails or if the server stops.
- **With `WebhookBlocking`**, the line is in the database: the `processing` files, in the order of `webhook_at`, so a restart loses nothing. 5 workers take the first one each time.
- A worker first moves `webhook_at` one minute later, and again every 30 seconds during the call, so that no other worker or server sends the same file. After a crash, the file waits until then.
- A new file enters the line after the check of the quota, and before those that have already failed.
- If the webhook fails, the file goes to the end of the line and the worker waits 1, 2, 4… up to 30 seconds, or until a new file arrives. So the number of calls doesn't depend on the number of files that wait.

---

## Data Backends

A [data backend](https://root-gg.github.io/plik/backends/data) implements the three methods of `data.Backend`. To add one, also add it to `NewDataBackend` in `server/server.go`.

- `DeleteFile` must not fail if the file doesn't exist: the cleaning would try again forever.
- What a backend needs to read a file again, such as the encryption key of S3, goes in `file.BackendDetails`. It never leaves the server.
- `stream` isn't chosen in the configuration: it's there for the streamed uploads. It keeps no content: the uploader waits until a download starts, or until `StreamTimeout`. `DeleteFile` cancels the upload.
- `testing` keeps the files in memory, for the tests.

## Metadata Backend

One implementation, with GORM, for SQLite, PostgreSQL and MySQL. See [Metadata Backends](https://root-gg.github.io/plik/backends/metadata).

- **GORM ignores the zero values of a struct**, in a condition and in an update. To write or filter on `false`, `0` or `""`, use `Select("Column")` or `Where("is_admin = ?", false)`. Otherwise the filter is silently dropped.
- `UpdateFileStatus` and `UpdateFile` take the status that the file should have now, and fail if another request changed it first. Don't change a status without this check.
- MySQL doesn't see the difference between `github:Jane` and `github:jane`. Use the ID of the user found, not the one you asked for.
- `ShortID` is a pointer, nil without a short link: the column is unique, and only accepts several rows without a value if they are null.

### Add a Column or a Table

A new database is created from the types of `common`, an existing one goes through the migrations. Do both:

1. Change the type in `common`, and add a migration at the end of `migrations.go`. The migration declares its own copy of the type: the one of `common` will change again. `UpdateFile`, `UpdateUser` and `UpdateUserProfile` only write the columns that they list. Remove a private column in `Sanitize()`.
2. For a new table, also change `initializeSchema`, the list of tables of `EraseFirst` in `metadata.go`, and the exporter and the importer.
3. Run `make test`, which needs `sqlite3`, then `make test-backends`, which needs Docker. They write a dump of the new schema in `metadata/dumps/`, for each database.
4. **Commit the dumps**, or the CI fails. The next versions load them all, to check that an old database can still be updated.

### Import and Export

[`plikd export` and `plikd import`](https://root-gg.github.io/plik/operations/import-export) copy the metadata, for example from SQLite to PostgreSQL.

- The export reads all the tables in one transaction: a file without its upload can't be imported.
- It includes the uploads that wait for the cleaning, for the same reason, but not the CLI logins.

---

## Start and Stop

`Start()` opens the metadata backend, creates the default administrator, then opens the data backends, reads the endpoints of the OIDC provider, and starts to listen.

- With `ListenPort = 0`, the system chooses the port, and `config.ListenPort` gets the real one. The tests use it.
- The default administrator is only created if it doesn't exist: changing `DefaultAdminPassword` later does nothing.
- A server can't be started twice.

`Configuration.Initialize()` checks the settings and computes the others, such as `DownloadURL`. A limit such as `MaxFileSize` has an old name, `MaxFileSizeStr`. The old one wins when the file has both, or the environment has both. `FeatureClients` depends on `FeatureApiTokens` and `FeatureAuthentication`: without tokens, a client can't log in.
