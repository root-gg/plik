# Architecture — Plik (System-Wide)

> How the parts of Plik fit together, and the rules they share. Start here, then open the file of the folder you change: see [Where to Look](#where-to-look).

---

## Overview

Plik is a temporary file upload system: files are uploaded, shared with a link, then deleted when they expire.

| Component | Location | Role |
|-----------|----------|------|
| Server (`plikd`) | `server/` | HTTP API, storage of the files and of their metadata. Also serves the web app |
| Web app | `webapp/` | Vue 3 single-page application |
| Command line client (`plik`) | `client/` | Uploads, archives, encryption, and an MCP server for AI assistants |
| Go library | `plik/` | HTTP client of the API, used by the command line client and by the end-to-end tests of the server |

```mermaid
graph LR
    CLI["Command line client<br/>client/"] --> GoLib["Go library<br/>plik/"]
    GoLib -->|HTTP API| Server["Server<br/>server/"]
    Webapp["Web app<br/>webapp/"] -->|HTTP API| Server
    Curl["curl"] -->|HTTP API| Server
    Server --> Data["Data backend: content of the files<br/>file, s3, swift, gcs"]
    Server --> Metadata["Metadata backend: everything else<br/>sqlite3, postgres, mysql"]
```

The library and the client use the types of `server/common` (`Upload`, `File`, `Configuration`...), so the JSON messages are defined only once. A change there also changes the API for the web app and for older clients.

## Where to Look

| To change | Read |
|-----------|------|
| The API, storage, logins, limits, cleaning | [server/ARCHITECTURE.md](server/ARCHITECTURE.md) |
| The web app | [webapp/ARCHITECTURE.md](webapp/ARCHITECTURE.md) |
| The `plik` command, `.plikrc`, encryption, MCP | [client/ARCHITECTURE.md](client/ARCHITECTURE.md) |
| The Go library, the end-to-end tests of the server | [plik/ARCHITECTURE.md](plik/ARCHITECTURE.md) |
| The tests with real databases, storage and login provider | [testing/ARCHITECTURE.md](testing/ARCHITECTURE.md) |
| Release archives, Docker image, Debian packages | [releaser/ARCHITECTURE.md](releaser/ARCHITECTURE.md) |
| GitHub Actions | [.github/ARCHITECTURE.md](.github/ARCHITECTURE.md) |
| The Helm chart | [charts/plik/ARCHITECTURE.md](https://github.com/root-gg/plik/blob/master/charts/plik/ARCHITECTURE.md) |

The endpoints, their parameters and their responses are in the [HTTP API reference](https://root-gg.github.io/plik/reference/api), the settings in the [configuration guide](https://root-gg.github.io/plik/guide/configuration).

---

## Life of an Upload

An `Upload` is a set of files that share the same options: time to live, one-shot, password... It is done in steps:

1. `POST /upload` creates the upload, with its options and the names of its files. The response has the IDs and the upload token.
2. `POST /file/...` sends the files, one request per file.
3. `GET /file/...` downloads a file, `GET /archive/...` all of them as a zip.
4. The cleaning routine of the server deletes the files, once the upload has expired or has been deleted.

`curl --upload-file` does the first two steps in one request (quick upload).

### States of a File

```mermaid
stateDiagram-v2
    [*] --> missing : declared
    missing --> uploading : upload starts
    uploading --> uploaded : upload ends
    uploading --> processing : upload ends, with WebhookBlocking
    processing --> uploaded : the webhook accepts the file
    processing --> removed : the webhook refuses the file, deleted or expired
    uploading --> missing : upload fails
    uploading --> deleted : stream ends
    uploaded --> uploading : refused, the user is over the quota
    processing --> uploading : refused, the user is over the quota
    uploaded --> removed : deleted, expired, or one-shot downloaded
    missing --> removed : deleted or expired before the upload
    uploading --> removed : deleted or expired during the upload
    removed --> deleted : content deleted from the data backend
```

- Only an `uploaded` file can be downloaded. The admins of the upload can also read a `processing` one: that's how the webhook gets it.
- **A streamed file is never stored**: it can only be downloaded while it is `uploading`.
- If an upload fails, the file goes back to `missing`, so the uploader can try again with the same ID.
- A one-shot file becomes `removed` before its first byte is sent, so that two people can't download it.
- The status is changed in the database only if it is still the expected one. This decides who wins between two requests, or between two servers. A deletion always wins.

### Links

- The page of an upload is `/#/?id=<upload ID>`. What follows `#` never reaches the server, so the web app can put secrets there.
- An upload can also have a short link, such as `/k7m2-x9qr`. It is easier to guess, so by default it is only created when asked for: see [Short Links](https://root-gg.github.io/plik/guide/security#short-links).
- Everywhere the API takes an upload ID, it also takes a short ID.
- Streamed files always keep their long link. A stream only lives in the memory of the server that receives it: with several servers, the proxy finds this server from the IDs. See [Multi-Instance Deployment](https://root-gg.github.io/plik/features/streaming#multi-instance-deployment).

---

## Access

| Sent by the caller | What it allows |
|--------------------|----------------|
| Nothing | Download the files of an upload whose ID is known. Upload, unless `FeatureAuthentication = "forced"` |
| Password of the upload | Download the files of a protected upload |
| Upload token (`X-UploadToken`) | Everything on this upload: read it without its password, add and delete files, delete it |
| API token (`X-PlikToken`) | Upload as a user, and everything on the uploads created with **this** token |
| Session cookie | Everything on the account, the tokens and the uploads of the user. For an administrator: every user and every upload |

- **Upload token**: created with each upload. It lets anonymous users manage their uploads. Whoever has it controls the upload, so the API only gives it to the uploader, the owner and the administrators.
- **API token**: made for the command line client. It gives no access to the account: a leaked token can only upload, and manage the uploads created with it.
- **Session**: a signed cookie, `plik-session`. The value of the `plik-xsrf` cookie must be sent in the `X-XSRFToken` header with every request that changes something. Otherwise another site could act for the user.
- **Password**: HTTP Basic authentication for `curl` and the command line client. The web app sends it once and gets a cookie, `plik-unlock-<upload ID>`, which gives the same access for 24 hours.
- **Removable upload**: anybody who has the link can delete the upload and its files. This is the purpose of this option.

`plik --login` gets an API token without copying it: the client shows a code, the user approves it in the web app, and the client receives the token. See [CLI Login](https://root-gg.github.io/plik/features/cli-client#cli-login).

The login providers are described in [Authentication](https://root-gg.github.io/plik/features/authentication), the steps of a login in [server/ARCHITECTURE.md](server/ARCHITECTURE.md#logins).

### Uploaded Files Are Not Trusted

A file can contain a page or a script made to act as the person who opens it. [Security](https://root-gg.github.io/plik/guide/security) explains the protections:

- The server finds the content type of a file from its content, not from what the uploader says. Only a streamed file keeps the type given by the uploader, as it's sent while it arrives. In both cases, the types that can run code are sent as `application/octet-stream`.
- Every download has headers that forbid scripts and frames.
- `DownloadDomain` serves the files from another domain, which doesn't get the cookies of the web app. With `PlikDomain` set too, this domain gives no access to the web app nor to the rest of the API.

### End-to-End Encryption

The web app and the command line client encrypt files with [age](https://age-encryption.org) and a passphrase before they send them. The server never gets the passphrase. It only knows that the upload is encrypted (`e2ee = "age"`), and refuses files that don't start with the header of age.

The web app must be able to decrypt what the client sends, and the other way round: see [Encryption](https://root-gg.github.io/plik/features/encryption).

---

## Limits

The [limits of the server](https://root-gg.github.io/plik/guide/configuration#limits) are in its configuration. Three of them can be changed for a user, only by an administrator: the maximum file size, total size and time to live.

| Value for a user | Meaning |
|------------------|---------|
| `0` | Same limit as the server |
| `-1` | No limit |
| `> 0` | This limit, which can be higher or lower than the one of the server |

- The total size is a limit per user: anonymous uploads don't have it.
- A time to live over the maximum is refused, not shortened.

## Configuration

`server/plikd.cfg` lists all the settings, with comments. Each one can also be set with an environment variable, for example `PLIKD_MAX_FILE_SIZE` for `MaxFileSize`. The environment wins over the file. An array replaces the one of the file, a map is merged into it.

Most features have a flag with up to [four states](https://root-gg.github.io/plik/guide/configuration#feature-flags): `disabled`, `enabled`, `default` and `forced`. The web app reads them from `GET /config` to know what to show. **The server must still check them**, as anybody can call the API.

To add a setting, change all of these:

1. `Configuration` and `NewConfiguration()` in `server/common/config.go`, and `server/plikd.cfg`. A feature flag also goes in `feature_flags.go`. **`GET /config` sends this type to everybody: a secret needs the tag `json:"-"`.**
2. The [Helm chart](https://github.com/root-gg/plik/blob/master/charts/plik/ARCHITECTURE.md#add-a-server-setting). The chart silently ignores a setting that it doesn't know.
3. `docs/guide/configuration.md`.

The [Debian package](releaser/ARCHITECTURE.md#debian-packages) replaces the default paths of `plikd.cfg` by their exact text: don't change these lines.

## Compatibility

Servers and clients are not updated together: an older client must work with a new server, and a new client with an older server. That's why some things exist twice, for example `DownloadDomain` and `DownloadURL` in the API, or the old names of the feature flags. Don't remove or rename a field of the API, of `plikd.cfg` or of `.plikrc`.

---

## Documentation

- `docs/` is the [documentation site](https://root-gg.github.io/plik/), made with VitePress. It is for the users and the administrators.
- The `ARCHITECTURE.md` files are for the people and the coding agents who change the code. They say what the code can't: how the parts fit together, why, and the traps. They are also pages of the site, except those of `charts/plik` and `testing/keycloak`.
- `changelog/` has one file per version. The client shows them when it updates itself.

`make docs` builds the site as the CI does. It copies the `ARCHITECTURE.md` files to `docs/architecture/`, and writes the help of the client and the `.plikrc` template in `docs/features/cli-client.md`. Commit this page when it changes, or the CI fails.

The build fails on a dead link:

- Between two `ARCHITECTURE.md` files, use a relative path, as above. `docs/copy_architecture.sh` turns it into the address of the page. A new file must be added to this script and to the menu in `docs/.vitepress/config.js`.
- From an `ARCHITECTURE.md` file to another page of the site, use the full address, so that the link also works on GitHub. The build doesn't check these.
