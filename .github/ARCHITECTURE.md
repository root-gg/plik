# Architecture — GitHub Actions (`.github/`)

> What the workflows do, and their rules. For the whole system, see the root [ARCHITECTURE.md](../ARCHITECTURE.md).

---

## Workflows

| Workflow | Starts on | Result |
|----------|-----------|--------|
| `tests.yaml` | Each push to a pull request | Tests, documentation, release build |
| `docker-build-pr.yaml` | The comment `docker build` on a pull request | The image `rootgg/plik:pr-<N>` |
| `docker-build-preview.yaml` | The label `preview` on a pull request, then each push | The same image, deployed at `https://pr-<N>.plik.bodji.net` |
| `master.yaml` | Each push to `master` | The image `rootgg/plik:dev` |
| `pages.yml` | A push to `master` that changes the documentation, and each stable release | The documentation site |
| `release.yaml` | A published release, pre-releases included | See [releaser/ARCHITECTURE.md](../releaser/ARCHITECTURE.md) |

The jobs run `make` targets, so you can run the same thing on your computer, for example `make test` or `make test-backends`.

### A File Is Out of Date

Some files of the repository are written by a command. The CI runs the command, and fails if a file changes. Run it and commit the result:

| Files | Command |
|-------|---------|
| `client/.plikrc`, `server/metadata/dumps/` | `make test`, then `make test-backends` for the dumps of the other databases |
| `docs/features/cli-client.md` | `make docs` |
| `charts/plik/README.md` | `make helm-docs` |

---

## Security

**The code of a pull request must never run in a job that has a secret.** It can come from anybody, and could send the secret away.

`docker-build-reusable.yaml` builds the image of a pull request, in two jobs. `build` runs its code, without any secret. `push` has the login of Docker Hub, and only copies the image: it must never check out the code.

- Only somebody who can write to the repository can start a build with a comment. The comment must be exactly `docker build`.
- The label `preview` only works for a branch of this repository, because GitHub gives no secret to a fork. For a fork, comment `docker build` after each push.

### Versions of the Actions

`workflows/actions.lock` records the commit of each action, and GitHub runs this commit even if the tag moves. If you add an action or change its version in a `uses:` line, update the file and commit it with your change, otherwise the job fails:

```bash
gh extension install github/gh-actions-lock   # Once
gh actions-lock
```

## The `gh-pages` Branch

The documentation, the APT repository and the Helm index share this branch. `keep_files: true` in `pages.yml` keeps the two others: without it, `apt install` and `helm repo add` stop working. See [releaser/ARCHITECTURE.md](../releaser/ARCHITECTURE.md#the-gh-pages-branch).
