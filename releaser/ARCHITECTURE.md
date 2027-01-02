# Architecture — Releaser (`releaser/`)

> How the release archives, the Docker image, the Debian packages and the Helm chart are built. For the whole system, see the root [ARCHITECTURE.md](../ARCHITECTURE.md).

---

## A Release

Publishing a release on GitHub starts the `release.yaml` workflow. It runs these scripts in this order:

1. `release.sh` builds the clients and the server archives in Docker, and pushes the Docker image.
2. `apt_release.sh` makes the Debian packages from the archives, and updates the APT repository.
3. `helm_release.sh` packages the chart, and updates the Helm repository.
4. The workflow attaches everything in `releases/` to the GitHub release.

What to prepare before a release (changelog, README, versions) is in [cut-release.md](https://github.com/root-gg/plik/blob/master/.agents/workflows/cut-release.md).

### Version

The version is the last git tag, or the `VERSION` variable. The version of the chart and of the packages comes from it: `Chart.yaml` has `__VERSION__`, replaced by `helm_release.sh`.

- **A version with a `-`, such as `1.5.0-RC1`, is a pre-release.** It doesn't become `latest` or `dev` on Docker Hub, and doesn't go in the APT repository. It can come from the branch of the next version, such as `1.7`, while `master` is for the fixes of the current one.
- **The tag must be a simple one, not an annotated one** (`git tag -a`). Otherwise `gen_build_info.sh` doesn't see that the commit is a release, and Docker Hub only gets the `dev` image.

---

## Docker Build

```mermaid
graph LR
    A["Web app<br/>plik-frontend-builder"] -->|webapp/dist| C["Server, once per platform<br/>plik-builder"]
    B["All the clients, once<br/>plik-client-builder"] -->|clients/| C
    B --> E["Client binaries<br/>plik-clients-archive"]
    C --> D["Server archives<br/>plik-release-archive"]
    C --> F["Docker image<br/>plik-image"]
```

- **The clients must be built before the server.** The server embeds their list, with their MD5 sums, in its build information. The web app shows this list, and a client updates itself from it. `make server` alone gives a server without clients.
- `build_server_release.sh` must not run `make clean`, which deletes the clients.
- `.dockerignore` must have `clients` and `webapp/dist`: otherwise the ones of your computer replace the ones built in Docker. It must not have `.git`: the build information comes from it.
- The server needs CGO for SQLite, so a C compiler for each platform. The binary is static: it's built on Debian and runs on Alpine.
- The image runs as the user 1000. A new named volume on `/var/lib/plik` gets this owner, a folder of the host doesn't.

## Debian Packages

`plik-server` has the server, the web app, the clients and a systemd service. `plik-client` only has the client.

- **`scripts/server-postinstall.sh` replaces the default paths of `plikd.cfg` by their exact text**, for example `"../webapp/dist"` by `/usr/share/plik/webapp/dist`. If you change one of these lines in `server/plikd.cfg`, change the script too, or the installed server doesn't find its files.
- `/etc/plik/plikd.cfg` can have secrets: only `root` and the group `plik` can read it. An upgrade keeps the changes of the administrator.
- The service can only write in `/var/lib/plik`.
- An upgrade restarts the service. The first installation doesn't start it, so that the administrator can configure it first.
- `apt_release.sh` stops if the package of one architecture is missing.
- The APT repository only keeps the last version. After a stable release, the packages are only there. The ones of a pre-release are attached to the GitHub release.

`apt_release.sh` needs the secrets `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE` to sign the repository. The computers of the users trust this key: with a new one, they must install it again.

## The `gh-pages` Branch

Three things share it: the documentation site, `apt/`, and the `index.yaml` of Helm. Each script must keep the files of the others.

- `apt_release.sh` replaces the whole branch by a single commit, without history: the old packages don't stay in the repository. It starts from the current files, to keep the ones of the others.
- The Helm index points to the chart of the GitHub release. If the workflow fails before it attaches the files, the index has a broken link.

---

## Try It Locally

```bash
docker buildx create --name plik-builder --use   # Once, to build for several platforms
make release                                     # Everything, in releases/
TARGETS=linux/amd64 make release                 # One platform, no builder needed
make deb DEB_TARGETS=amd64                       # The Debian packages, needs nfpm
make helm                                        # The Helm chart, needs helm
```

`make deb-publish` and `make release-and-push-to-docker-hub` publish for real.
