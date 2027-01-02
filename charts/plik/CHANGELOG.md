# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- `secrets.webhookUrl` and `plikd.WebhookMetadata`: send a message to this address for each file that arrives
- `plikd.WebhookBlocking`: hide each file until the webhook answers

## [1.6.0]

### Changed
- `plikd.MaxFileSize`, `plikd.MaxUserSize`, `plikd.DefaultTTL`, `plikd.MaxTTL` and `plikd.StreamTimeout` replace the same names with `Str` at the end, which still work and win when both are set. With `helm upgrade --reuse-values`, keep using the old names

### Removed
- `plikd.SslEnabled`, `plikd.SslCert`, `plikd.SslKey` and `plikd.TlsVersion`: they never worked, because the chart can't mount a certificate and its probes use HTTP. Use the ingress for HTTPS
- `autoscaling.minReplicas`, `autoscaling.maxReplicas` and `autoscaling.targetCPUUtilizationPercentage`: nothing used them. `autoscaling.enabled` still leaves the number of replicas to your own HorizontalPodAutoscaler

### Fixed
- With `plikd.Path` or `plikd.NoWebInterface`, the pod was never ready: the probes now ask `/health` instead of `/`

## [1.5.2]

No Helm chart changes in this release.

## [1.5.1]

### Changed
- `plikd.TlsVersion` defaults to `tlsv12`, like Plik itself. It only matters with `plikd.SslEnabled`

### Fixed
- `plikd.StreamTimeoutStr`, announced in 1.4.1, was ignored
- The documentation put the secrets under `plikd`. The chart stores the ones of `plikd.DataBackendConfig` and `plikd.MetadataBackendConfig` in a ConfigMap, in plain text, and ignores the others. If your values have a `SecretAccessKey` or a database password there, move it to `secrets.dataBackend` or `secrets.metadataBackend`

## [1.5.0]

### Added
- New `plikd.FeatureShortLink` and `plikd.ShortLinkLength` values to configure short links (default: `enabled`, 8 characters)
- New `plikd.FeatureE2EE` value to configure end-to-end encryption (default: `enabled`)

## [1.4.5]

No Helm chart changes in this release.

## [1.4.4]

### Added
- New `extraObjects` value to deploy arbitrary extra Kubernetes manifests alongside the chart (e.g. ExternalSecrets, NetworkPolicies, RBAC rules). Supports three forms: **dict** (recommended — Helm deep-merges dicts across multiple `-f` files, so each file can add its own key independently), **list** (single values file), or **string** (supports inline Go template expressions). All forms support `tpl`.

## [1.4.3]

### Fixed
- Add missing `serviceaccount.yaml` template — `serviceAccount.create: true` now correctly creates a ServiceAccount resource

### Added
- New `serviceAccount.automount` value to control `automountServiceAccountToken` on the ServiceAccount (default: `false`)

## [1.4.2]

### Added
- New `DefaultAdminLogin` config option (and `secrets.defaultAdminPassword` in Helm) to automatically create a local admin user on first startup — idempotent, skipped if the user already exists
- New `FeatureApiTokens` config option to globally disable API token creation and usage (`disabled`/`enabled`, default: `enabled`)

### Changed
- New `BucketLookup` S3 data backend config option (`"auto"` / `"dns"` / `"path"` — path-style required for Cloudflare R2 and some MinIO deployments)

## [1.4.1]

### Changed
- New `StreamTimeoutStr` server config option (configurable streaming download timeout)
- `DownloadDomain` behavior fix: UI/API restriction only applies when `PlikDomain` is also set
- `settings.json` footer support (custom HTML footer takes precedence over `AbuseContact`)

## [1.4.0]

### Added
- `PlikDomain` config value for OAuth redirects, CORS, and download domain redirects
- `helm-docs` annotations in `values.yaml` and generated chart `README.md`

## [1.4-RC5]

No Helm chart changes in this release.

## [1.4-RC4] — Initial Release

### Added
- Helm chart for deploying Plik on Kubernetes
- `secrets:` top-level block in `values.yaml` for all sensitive credentials
  (`googleApiSecret`, `ovhApiKey`, `ovhApiSecret`, `oidcClientSecret`, `dataBackend`, `metadataBackend`)
- `secrets.existingSecret` — bring-your-own Secret support
- `plik.secretName` Helm helper for consistent Secret name resolution
- `secret.yaml` reads credentials exclusively from `secrets.*` values
- `deployment.yaml` with `optional: true` on `envFrom.secretRef` so pods start cleanly without a Secret
- `dbPersistence` — dedicated PVC for the SQLite metadata database
- Ingress template, post-install notes, Kubernetes deployment guide
- Explicit key ordering in `configmap.yaml` for deterministic rendering
