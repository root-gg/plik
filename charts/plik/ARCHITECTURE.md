# Architecture — Helm Chart (`charts/plik/`)

> Why the chart is made this way, and its traps. To install it, see [Kubernetes](https://root-gg.github.io/plik/guide/kubernetes) and the [README](README.md). For the whole system, see the root [ARCHITECTURE.md](../../ARCHITECTURE.md).

---

## Configuration and Secrets

The server reads `plikd.cfg`, then the environment variables, which win.

| Values | Goes in | The server gets it as |
|--------|---------|------------------------|
| `plikd.*` | A ConfigMap, in plain text | `plikd.cfg` |
| `secrets.*` | A Secret | Environment variables |

- **Never put a secret under `plikd`**: anybody who can read the ConfigMap gets it. This includes the keys of `DataBackendConfig` and the password in the `ConnectionString` of `MetadataBackendConfig`. Put them in `secrets.dataBackend` and `secrets.metadataBackend`: the server merges them into the maps of `plikd.cfg`.
- `secrets.existingSecret` uses a Secret made by something else, such as Vault. It must have the names of the [environment variables](https://root-gg.github.io/plik/guide/kubernetes#secrets-management). In a template, get its name with the `plik.secretName` helper.

### Add a Server Setting

The templates list each setting by name. **The chart silently ignores a value that they don't have.**

1. Add it to `values.yaml`, with a `# --` comment for the README.
2. Add it to `templates/configmap.yaml`, or to `templates/secret.yaml` for a secret.
3. Run `make helm-docs` and commit `README.md`, or the CI fails. To change the text of the README, edit `README.md.gotmpl`.
4. Add a line under `[Unreleased]` in `CHANGELOG.md`.

### Traps

- The port 8080 is written in the templates: leave `plikd.ListenPort` as it is.
- A change of `plikd.cfg` alone doesn't restart the pods. Run `kubectl rollout restart`.

## Persistence

There are two volumes: `persistence` for the files, `dbPersistence` for the SQLite database. With a remote storage or database, its volume is not used.

| `kind` | Volumes |
|--------|---------|
| `Deployment` | Shared by all the pods. Off by default: **everything is lost when the pod is replaced**, until you set `enabled: true` in both |
| `StatefulSet` | Two for each pod, always created: `enabled` and `accessModes` are ignored |

To run several pods, use PostgreSQL or MySQL, and a storage that they all reach. Otherwise each pod has its own uploads.

## Version

`Chart.yaml` has `__VERSION__` instead of a version. `releaser/helm_release.sh` replaces it with the tag of the release, so the chart and the server always have the same version. To install the chart from the sources, run `make helm-install`.

## extraObjects

`extraObjects` adds any Kubernetes object to the release, such as an ExternalSecret or a NetworkPolicy. `values.yaml` has examples of its three forms:

| Form | With several `-f` files |
|------|-------------------------|
| Map (recommended) | Helm merges them. The key is only a name for this merge |
| List, or string | The last file replaces the others |

All of them can use the templates of Helm, such as `{{ .Release.Name }}`.
