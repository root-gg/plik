# Architecture — Web App (`webapp/`)

> How the web app works inside, and what not to break. For the API that it calls, the states of a file and the access rules, see the root [ARCHITECTURE.md](../ARCHITECTURE.md). For what the users see, see [Web UI](https://root-gg.github.io/plik/features/web-ui).

---

## Where to Look

The web app is a Vue 3 single-page application, built with Vite and Tailwind CSS. `npm run build` writes it to `dist/`, and the server sends these files as they are.

| To change | Look in `src/` |
|-----------|----------------|
| A page | `views/`: one file per page. `RootView` chooses between the upload page and the page of an upload |
| The address of a page, who can open it | `address.js`, `router.js` |
| A call to the server | `api.js` |
| An option of an upload | `views/UploadView.vue`, `components/UploadSidebar.vue` and `components/UploadBadges.vue` |
| How files are sent and downloaded | `views/DownloadView.vue`, `components/FileRow.vue` |
| How the content of a file is shown | `components/FileViewer.vue` |
| The session, acting as another user | `authStore.js` |
| What the server allows | `config.js`: the answer of `GET /config`, and the functions that read the feature flags |
| Name, themes, languages, other customizations | `settings.js`, `public/settings.json`, `public/themes/` |
| Texts | `src/locales/*.json` |

There is no state library. The state shared by several pages is in small modules, such as `config.js` or `authStore.js`, that export a reactive object.

## Start

`main.js` shows the page when all of this is done, in this order:

1. The configuration of the server and `settings.json` are loaded at the same time.
2. The session is checked with `GET /me`. The configuration tells if there are sessions, the settings which themes and languages a user can have.
3. The router starts. It needs both the configuration and the user to know if a page needs a login.

If the server can't answer, `App.vue` shows the error instead of the page. A 401 or a 403 from `/me` only means that nobody is logged in.

---

## Addresses

The router only knows one address for the page of an upload: `/?id=<upload ID>`. `address.js` converts it to the one of the address bar:

| Address bar | Page |
|-------------|------|
| `/#/?id=<upload ID>&file=...` | An upload |
| `/k7m2-x9qr#file=...` | The same with a short link |
| `/#/login`, `/#/home/uploads`... | The other pages |

- **What can be secret stays after the `#`**: the browser doesn't send it to the server. It can be the passphrase (`key`) or the upload token (`uploadToken`). The page removes both from the address as soon as it has read them.
- **Always build a link with `getUploadURL()` or `getUploadRoute()`**, and start the others with `base`. With a short link, the path of the page isn't the root of the web app.
- **Plik can be served under a path**, such as `/plik/`. The path isn't known when the web app is built, so `index.html`, the themes, the flags and `settings.json` have relative addresses. Don't start one with `/`.
- `getFileURL()` gives the link to share. `getPreviewURL()` is for what the page itself shows: the server doesn't count it as a download, and it never uses the short link. A short link stays the same when a file is replaced, so the browser would show the old one.

### Pages That Need a Login

`requiresLogin()` in `router.js` is the only place with this rule. When authentication is `forced`, the login page, the page of an upload and the page of the clients stay public.

The wanted page is kept in `sessionStorage`, because a login with Google or GitHub leaves the web app. All the logins come back to `/#/login`, and the router sends the user to the wanted page.

---

## Calls to the Server

`apiCall()` in `api.js` adds the headers that the server expects: the XSRF token, `X-ClientApp`, and the user that an administrator acts as. It throws `{ status, message }`.

- `uploadFile()` doesn't use it. It needs `XMLHttpRequest`, as `fetch` doesn't tell the progress of an upload. A header for all the calls must be added in both.
- Some answers are plain text: a `DELETE` returns `ok`, not the new state. Get the upload again after a change.
- An error page in HTML comes from a proxy, not from Plik: its content isn't shown.
- `isFeatureEnabled('one_shot')` reads `feature_one_shot` in the answer of `/config`. A flag that doesn't exist counts as enabled, so check the name.

---

## Upload

Two pages share the work:

1. `UploadView` prepares the files and the options, and creates the upload. It sends the names of the files, each with a `reference`, so that the server returns an ID for each one.
2. It leaves the files, the passphrase and the password in `pendingUploadStore.js`, and opens the page of the upload.
3. `DownloadView` takes them, once, and sends the files, five at a time. It does the same for the files added later, which get their ID when they are sent.

- **Always send a file with `uploadFileEntry()`.** It's the only place that encrypts: a file sent another way would be in clear in an encrypted upload.
- While files are sent, the page changes their status itself. It gets the upload again at the end, or after an error.
- During this time the list only shows the files that the server has: `uploaded` and `processing`, and also `uploading` for a stream. The others are in the panel of the pending files. Removed files stay in the list, in grey.
- A `processing` file waits for the webhook of the server. The page gets the files again every 5 seconds until none is left.
- **Retry**: after an error, `uploadFileEntry()` looks at what the server has. If it has the file, only its answer was lost. Otherwise Retry sends it again with the same ID.
- **Cancel**: stopping the request isn't enough. The server knows the file since the creation of the upload, and the visitors would still see it as waiting. So the page also deletes it, by its ID. An added file has none until it is uploaded, so the page finds it by its name.
- Nothing can be added to a streamed upload.

The page has two kinds of errors. `error` replaces the page, for an upload that can't be shown at all. `uploadError` is a banner at the top of the page, for everything else. An error on one file is shown next to it, with a button to try again.

The names of the files are unique in an upload. Both pages refuse a name that is already in the list, but only the server checks a file that is renamed. The limit of 1024 characters is in the web app and in the server.

### Upload Token

The upload token gives all the rights on an upload. `tokenStore.js` keeps it in memory only, never in the storage of the browser. So after a refresh, an anonymous uploader is a simple visitor again: they need the admin link, which the page shows them after the upload.

The token and the pending files are stored under the ID that is in the address: the short one, if the upload has one. `getUploadRoute(upload).query.id` gives it.

### Password

`GET /upload/{id}` answers 401 with `X-Plik-Password: required` for a protected upload. `UnlockForm` asks for the password, and exchanges it for a cookie that scripts can't read.

- The uploader gets this cookie too, with the upload token: an image or a download link can't send a header.
- A direct link to a file comes to this page when it needs the password, with the link in `download=`. Anybody can write this parameter: `downloadTarget()` only accepts a link to the same upload on this server, or it would send the visitor to any site.
- The server never returns the password. The page can only show it right after the upload.

### End-to-End Encryption

See [Encryption](https://root-gg.github.io/plik/features/encryption) for the users. `crypto.js` uses `age-encryption`.

- **The passphrase never goes to the server.** It's in memory, and in the link only if the user asks for it, which is off by default.
- An empty passphrase is refused, or the files would be marked as encrypted and sent in clear.
- The page of an encrypted upload asks for the passphrase if it doesn't have it, and decrypts a file when it's downloaded. The viewer doesn't show encrypted files.
- A file is encrypted and decrypted as a whole, before it's sent or saved. A very large one can be too much for the browser.

---

## Files and Comments Are Not Trusted

They come from somebody else, and are shown in the page of Plik, next to the session of the visitor.

- **Never give the result of `marked` to `v-html`: always use `renderMarkdown()`**, for the comments and the Markdown files. It removes the scripts. It also removes the forms, styles, pop-ups, SVG, and all the classes except those of code and diagrams, so that a comment can't imitate Plik and ask for a password.
- Mermaid draws after that, and needs SVG and styles. It has its own protection, in `configureMermaid()`. A diagram can't change these settings.
- The only other `v-html` is the footer, which the administrator writes.
- The viewer doesn't show SVG images, as they can contain scripts. The server sends them as `application/octet-stream` for the same reason.

### Viewer

The page of an upload shows texts, images, videos and audio files.

- The server tells if a file is a text (`isText`). Over 5 MB, it isn't shown.
- `viewableFiles` in `DownloadView` is the only list of the files that can be shown. It's empty for one-shot uploads, as the viewer would take the only download, and for streams.
- A text is decoded with the charset sent by the server. `response.text()` always takes UTF-8, and would break the others.
- If an upload has only one file, and the viewer can show it, it opens by itself.
- `file=` in the address is the open file. The page updates it with `router.replace()`, so that each file doesn't add a step to the history. `t=` is the position in a video or an audio file: only the button that copies a link at the current time adds it.
- Mermaid replaces the text of a diagram by its drawing, and needs the element in the page: call `initMermaidInElement()` after `nextTick()`. The text is kept in `data-source`, to draw again when the theme changes.

The code editor, its syntax detection and Mermaid are large: they are only loaded when they are needed. Keep them out of the first page.

---

## User and Administrator Pages

`HomeView` (`/home`) has the statistics, uploads and tokens of the user. `AdminView` (`/admin`) has the statistics, users and uploads of the server. They use the same components for what they share, such as the uploads and the form of a user.

- The tab, the sort and the filters are in the address, so that a refresh and a copied link keep them.
- **The API token used as a filter isn't in the address.** The whole token would stay in the history, and leak with a copied link.
- The limits of a user are `0` for the limit of the server and `-1` for no limit: see [Limits](../ARCHITECTURE.md#limits).
- Sizes are in units of 1000, as on the server: 1 GB is 1,000,000,000 bytes. Don't divide by 1024.

An administrator can act as another user. `authStore.js` then adds `X-Plik-Impersonate` to the calls and replaces `auth.user`. `auth.originalUser` stays the administrator, and goes back to `auth.user` at the end. The server ignores this header on the routes of the administrators.

---

## Customization

`settings.json` can be changed on a server without building the web app: name, logo, themes, languages, footer, custom CSS and JavaScript. See [Customization](https://root-gg.github.io/plik/features/web-ui#customization).

- The default name in `settings.js` is empty, not "Plik". So the logo and the title of a company that uses its own name never show "Plik", even if this file can't be loaded.
- The CSS class `plik-logo-text` of the logo is for the custom CSS: keep it.
- The fonts are served by Plik. Don't load anything from another site.

### Theme and Language

They work the same way. The value comes from the account of the user, then the browser (`localStorage`), then `settings.json`. A value that isn't in the list of `settings.json` is ignored. A change is saved in the browser, and in the account of a user who is logged in.

- `dark` is in `style.css`. The other themes are files of `public/themes/`, loaded when they are used. They change the value of the color tokens of `style.css`: use these tokens in the components, such as `text-surface-300`, so that each theme works.
- A theme must set `color-scheme`: the code editor and Mermaid read it to know if the page is dark.
- `index.html` hides the page until `data-theme` is set, to avoid a flash. Without it, the page stays empty.
- `en.json` is the reference: the other languages must have the same keys and the same parameters, and `npm test` checks it. In a page, use <code v-pre>{{ $t('common.delete') }}</code>.
- To add a language, see [Adding a New Language](https://root-gg.github.io/plik/features/internationalization#adding-a-new-language). Flags are SVG files, because Linux doesn't show the flag emojis.
- The errors of the server are in English only.

### Layout

- Below 768 px (`md`), the sidebar goes above the page. The names of the files get their own line below `lg`, because the sidebar takes much of the width.
- Long links need `min-w-0` and `overflow-hidden` on their container, or they make the whole page wider than a phone.
- The shared styles of `style.css`, such as `btn` or `glass-card`, are utilities of Tailwind CSS 4 (`@utility`).

---

## Development and Tests

`npm run dev` starts the web app on port 5173 and sends the calls of the API to a server on port 8080. **A new path of the API must be added to the proxy** in `vite.config.js`, or it only works once it's built.

- `npm test` runs the unit tests of `src/__tests__/`, without a browser.
- `make test-frontend-e2e` builds everything, then runs the tests of `e2e/` in Chromium. See [Contributing](https://root-gg.github.io/plik/contributing) for the other commands.

The end-to-end tests start two servers from `server/plikd`: one on port 8585, and one under a path, `/sub/`, on port 8586.

- They use `dist/`: run `npm run build` after a change if you start them with `npx playwright test`.
- Outside the CI, they use a server that already listens on these ports, even an old one.
- Under a path, open the page with `page.goto('./')`: `'/'` is the root of the server, outside of the path. The `authenticatedPage` fixture only works without a path.
