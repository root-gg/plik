# HTTP API

Full REST API reference. All endpoints accept/return JSON unless noted.

## Public Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/config` | Server configuration (feature flags, limits, `downloadURL`) |
| `GET` | `/version` | Build info — public, richer for admin sessions (see below) |
| `GET` | `/qrcode?url=...&size=...` | Generate QR code PNG |
| `GET` | `/health` | Health check |

## Upload & File Endpoints

Authentication: session cookie or `X-PlikToken` header.

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/` | Quick upload: create upload + add file |
| `PUT` | `/{filename}` | Quick upload, the request body is the file: `curl --upload-file beach.jpg https://plik.example.com/` |
| `POST` | `/upload` | Create upload with options |
| `GET` | `/upload/{uploadID}` | Get upload metadata |
| `DELETE` | `/upload/{uploadID}` | Delete upload |
| `POST` | `/upload/{uploadID}/shortlink` | [Give a short link to an existing upload](#create-short-link-post-upload-uploadid-shortlink) |
| `POST` | `/upload/{uploadID}/unlock` | [Unlock a password-protected upload in the web app](#unlock-an-upload-in-the-web-app-post-upload-uploadid-unlock) |
| `POST` | `/file/{uploadID}` | Add file (multipart) |
| `POST` | `/file/{uploadID}/{fileID}/{filename}` | Add file with known ID (stream mode) |
| `DELETE` | `/file/{uploadID}/{fileID}/{filename}` | Remove file |
| `GET` | `/file/{uploadID}/{fileID}/{filename}` | Download file |
| `HEAD` | `/file/{uploadID}/{fileID}/{filename}` | File metadata |
| `POST` | `/stream/{uploadID}/{fileID}/{filename}` | Stream upload |
| `DELETE` | `/stream/{uploadID}/{fileID}/{filename}` | Cancel stream upload |
| `GET`, `HEAD` | `/stream/{uploadID}/{fileID}/{filename}` | Stream download |
| `GET`, `HEAD` | `/archive/{uploadID}/{filename}` | Download all files as zip |
| `GET`, `HEAD` | `/{shortID}` | Upload page |
| `GET`, `HEAD` | `/{shortID}/{filename}` | Download file |

`{uploadID}` can be the ID of an upload or its short ID.

### GET /version

Public endpoint. All callers receive `version`, `clients`, and `releases`. Admin sessions receive the full build details:

| Field | Public | Admin only |
|-------|--------|------------|
| `version` | ✅ | |
| `clients` | ✅ | |
| `releases` | ✅ | |
| `date` | | ✅ |
| `user` | | ✅ |
| `host` | | ✅ |
| `gitShortRevision` | | ✅ |
| `gitFullRevision` | | ✅ |
| `goVersion` | | ✅ |
| `isRelease` | | ✅ |
| `isMint` | | ✅ |

---

### Create Upload (POST /upload)

```json
{
    "ttl": 86400,
    "extend_ttl": false,
    "oneShot": false,
    "removable": true,
    "stream": false,
    "login": "foo",
    "password": "bar",
    "comments": "optional markdown",
    "e2ee": "age",
    "shortLink": true
}
```

Response:

```json
{
    "id": "TczL35OTIb3InNr6",
    "shortId": "k7m2-x9qr",
    "uploadToken": "50lGHbLEIrpJOl4uECddTI7pga...",
    "downloadDomain": "https://dl.example.com",
    "downloadURL": "https://dl.example.com/sub",
    "files": []
}
```

`e2ee` — only for files encrypted by the client: with `"age"`, the server refuses the files that aren't encrypted with [age](../features/encryption), and the web app asks for the passphrase. Leave it out for plain files.

`downloadDomain` — raw domain configured as `DownloadDomain`, kept for backward compatibility.
`downloadURL` — fully-qualified base URL for file/archive links. Present when `PlikDomain` or `DownloadDomain` is configured. Uses `DownloadDomain + Path` when set, otherwise `PlikDomain + Path`. Absent when neither domain is configured — clients should fall back to the URL they used to reach the server.

`shortId` — ID to use in the short links `/{shortID}` and `/{shortID}/{filename}`. Only present if the upload has a short link: created with `shortLink`, [added later](#create-short-link-post-upload-uploadid-shortlink), or forced by the server. Letter case doesn't matter.

### Create Short Link (POST /upload/{uploadID}/shortlink)

Gives a short link to an existing upload. No request body, and the same authorization as adding a file, such as the `X-UploadToken` header. The response is the upload with its `shortId`. The long link still works, and a second call returns the same `shortId`.

Returns a `400` if short links are disabled. A short link can't be removed.

### Add File (POST /file/{uploadID})

Send as `multipart/form-data` with `file` field. The `X-UploadToken` header is required (returned from upload creation).

File names must be different within an upload: creating an upload with two files of the same name, or adding a file whose name is taken, returns a 400. Removing a file frees its name.

If the upload fails, send the file again with the same ID, or the same name.

### Download File

The upload token is not required for public uploads. For password-protected uploads, provide HTTP Basic auth with the upload's password. Any login works: `curl -u :password`.

HTTP Range requests (`Range` header) are supported on file downloads, allowing partial content retrieval (206 responses).

### Download Counters

Files in upload responses have two more fields when the caller is an admin of the upload (its owner or a server admin). They are omitted for anybody else, and when the file has never been downloaded.

| Field | Type | Description |
|-------|------|-------------|
| `downloads` | `int` | Number of times the file has been downloaded |
| `lastDownloadedAt` | `string` | Date of the last download |

An archive download counts as one download of each of its files. These are not counted:

- previews on the download page of the web app (`preview` query parameter)
- [link preview bots](../guide/security#link-preview-bot-protection)
- `HEAD` and `Range` requests, so resuming a download or playing a video or an audio file in the browser adds nothing

### Unlock an upload in the web app (POST /upload/{uploadID}/unlock)

For the web app only: API clients should keep sending HTTP Basic credentials.

- **When:** a request with `X-ClientApp: web_client` got a `401` with `X-Plik-Password: required`
- **Request:** either a JSON body containing `password`, or an `X-UploadToken` header
- **Response:** the `plik-unlock-{uploadID}` cookie, which gives the same access as the password for 24 hours, or `401` if the password or token is wrong

### GET /config — Selected Response Fields

| Field | Type | Description |
|-------|------|-------------|
| `downloadDomain` | `string` | Raw configured `DownloadDomain` (backward compat) |
| `downloadURL` | `string` | Base URL for file/archive links. Present when `PlikDomain` or `DownloadDomain` is configured (`DownloadDomain + Path`, or `PlikDomain + Path`). Absent otherwise |
| `plikDomain` | `string` | Configured `PlikDomain` (public server URL, no path) |
| `maxFileSize` | `int` | Max file size in bytes (`-1` = unlimited) |
| `feature_*` | `string` | Feature flag values: `disabled`, `enabled`, `default`, `forced` |

## Authentication Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/auth/google/login` | Get Google consent URL |
| `GET` | `/auth/google/callback` | Google OAuth callback |
| `GET` | `/auth/github/login` | Get GitHub consent URL |
| `GET` | `/auth/github/callback` | GitHub OAuth callback |
| `GET` | `/auth/ovh/login` | Get OVH consent URL |
| `GET` | `/auth/ovh/callback` | OVH callback |
| `GET` | `/auth/oidc/login` | Get OIDC consent URL |
| `GET` | `/auth/oidc/callback` | OIDC callback |
| `POST` | `/auth/local/login` | Login `{ "login": "...", "password": "..." }` |
| `POST` | `/auth/cli/init` | Start a CLI login `{ "hostname": "..." }` |
| `POST` | `/auth/cli/approve` | Approve a CLI login `{ "code": "...", "comment": "..." }` |
| `POST` | `/auth/cli/poll` | Ask if a CLI login is approved `{ "code": "...", "secret": "..." }` |
| `GET` | `/auth/logout` | Logout |

## User Endpoints

Requires authenticated session cookie.

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/me` | Current user info |
| `PATCH` | `/me` | Update self-editable profile fields (`name`, `email`, `theme`, `language`) |
| `DELETE` | `/me` | Delete own account |
| `GET` | `/me/token` | List tokens (paginated) |
| `POST` | `/me/token` | Create token `{ "comment": "..." }` |
| `DELETE` | `/me/token/{token}` | Revoke token |
| `GET` | `/me/uploads` | List uploads (paginated, filterable) |
| `DELETE` | `/me/uploads` | Remove all uploads |
| `GET` | `/me/stats` | User statistics |

## Admin Endpoints

Requires admin session cookie.

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/user` | Create user (`409` if the login already exists) |
| `GET` | `/user/{userID}` | Get user info |
| `POST` | `/user/{userID}` | Update user, or yourself. Send the whole user: a field left out is reset, except the password. To change your own password, add `password` and `currentPassword` |
| `DELETE` | `/user/{userID}` | Delete user |
| `GET` | `/stats` | Server statistics |
| `GET` | `/stats/daily` | [Daily statistics](#daily-statistics) |
| `GET` | `/users` | List all users (paginated, filterable) |
| `GET` | `/users/search?q=...` | Search users (optional: `provider`, `admin`, `limit`) |
| `GET` | `/uploads` | List all uploads (paginated, filterable) |

### Daily Statistics

`GET /stats/daily` returns the statistics of each day (UTC), oldest first. Days without any upload or download are omitted.

```json
[
    { "day": "2026-12-20", "files": 12, "totalSize": 73400320, "downloads": 45 },
    { "day": "2026-12-21", "files": 3, "totalSize": 1048576, "downloads": 8 }
]
```

| Field | Type | Description |
|-------|------|-------------|
| `files` | `int` | Number of files uploaded |
| `totalSize` | `int` | Size of the files uploaded, in bytes |
| `downloads` | `int` | Number of [downloads](#download-counters) |

Days are kept forever: removing an upload doesn't change them, whereas `GET /stats` only covers the uploads still on the server.

## Pagination

Paginated endpoints use **cursor-based** pagination. Parameters can be passed as query strings or as a JSON object in the `X-Plik-Paging` header.

| Parameter | Default | Description |
|-----------|---------|-------------|
| `limit` | `20` | Max results per page |
| `order` | `desc` | Sort order (`asc`/`desc`) |
| `before` | | Cursor: fetch items before this ID |
| `after` | | Cursor: fetch items after this ID |

Paginated responses use this envelope:

```json
{
    "before": "cursor-id-for-previous-page",
    "after": "cursor-id-for-next-page",
    "total": 142,
    "results": [...]
}
```

Pass the `after` value as the `after` query parameter to fetch the next page. Pass `before` to go backwards. A `null` cursor means there are no more pages in that direction.

## Upload Filters

Upload listing endpoints (`/me/uploads`, `/uploads`) accept these optional query parameters:

| Parameter | Type | Description |
|-----------|------|-------------|
| `sort` | `string` | `size` to sort by total upload size, `downloads` to sort by total downloads (default: `createdAt`) |
| `user` | `string` | Filter by user ID (admin only) |
| `token` | `string` | Filter by the API token that created the upload |
| `oneShot` | `bool` | Filter one-shot uploads |
| `removable` | `bool` | Filter removable uploads |
| `stream` | `bool` | Filter stream uploads |
| `extendTTL` | `bool` | Filter extend-TTL uploads |
| `password` | `bool` | Filter password-protected uploads |
| `e2ee` | `bool` | Filter end-to-end encrypted uploads |

## User Filters

User listing endpoints (`/users`) accept:

| Parameter | Type | Description |
|-----------|------|-------------|
| `sort` | `string` | `size` to sort by `totalSize`, the size of the uploaded files of the user (default: `createdAt`) |
| `user` | `string` | Filter by user ID |
| `provider` | `string` | Filter by login provider (e.g. `google`, `ovh`, `oidc`, `local`) |
| `admin` | `bool` | Filter admin/non-admin users |
