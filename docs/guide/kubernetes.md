# Kubernetes (Helm)

> [!IMPORTANT]
> **Data Safety Warning**: For production deployments, we strongly advise using a **dedicated SQL database** (PostgreSQL or MySQL) for metadata, and enabling **persistence** (PVC) or using a **remote backend** (S3, GCS, Swift) for file storage to ensure no data is lost.

Plik provides a Helm chart to deploy it on Kubernetes.

The chart source is located in `charts/plik/`.

## Installation

### From Repository

```bash
helm repo add plik https://root-gg.github.io/plik
helm repo update
helm install plik plik/plik
```

### From Source

This needs Go.

```bash
git clone https://github.com/root-gg/plik.git
cd plik
make helm-install
```

## Configuration

The chart supports several modes of deployment. Most Plik [configuration](./configuration.md) options are available under the `plikd` key in `values.yaml`. For HTTPS, use the [ingress](#service-and-ingress).

### Values Reference

A complete table of all configurable values with types, defaults, and descriptions is available in the chart's [README](https://github.com/root-gg/plik/blob/master/charts/plik/README.md#values).

The README is auto-generated with [helm-docs](https://github.com/norwoodj/helm-docs). To regenerate after editing `values.yaml`:

```bash
make helm-docs
```

### Persistence

Plik requires two types of persistent storage when using the `file` data backend:

| PVC | `values.yaml` key | Default mount path | Stores |
|-----|------------------|--------------------|--------|
| File data | `persistence` | `/home/plik/server/files` | Uploaded files |
| Database | `dbPersistence` | `/home/plik/server/db` | SQLite metadata (`plik.db`) |

By default both use `emptyDir` (data is lost on pod restart). For production, enable both.

> [!WARNING]
> If you only enable `persistence` (file data PVC) but not `dbPersistence`, the SQLite database will still be on `emptyDir`. Restarting the pod will delete all metadata — uploaded files will survive on the PV but Plik will not know about them.

#### StatefulSet (Recommended when using File Data Backend)

`StatefulSet` is recommended for the `file` backend as each pod gets its own stable PVCs via `volumeClaimTemplates`.

```yaml
kind: StatefulSet

persistence:
  size: 10Gi

dbPersistence:
  size: 1Gi
```

#### Deployment (Recommended when using Cloud Data Backends)

If you use S3, GCS, or Swift for file storage, a standard `Deployment` is more appropriate. Enable `dbPersistence` to preserve the SQLite database across pod restarts.

```yaml
kind: Deployment

dbPersistence:
  enabled: true
  size: 1Gi

plikd:
  DataBackend: s3
  DataBackendConfig:
    Endpoint: "s3.amazonaws.com"
    Bucket: "my-bucket"
    UseSSL: true

secrets:
  dataBackend:
    AccessKeyID: "access_key_id"
    SecretAccessKey: "access_key_secret"
```

#### Custom Database Connection String

The default `MetadataBackendConfig.ConnectionString` is `/home/plik/server/db/plik.db` (inside the `dbPersistence` volume). Override it to use PostgreSQL or MySQL instead:

```yaml
plikd:
  MetadataBackendConfig:
    Driver: "postgres"

secrets:
  metadataBackend:
    ConnectionString: "host=pg.example.com user=plik password=db_password dbname=plik sslmode=require"
```

When using a remote database, `dbPersistence` is not needed.

### Secrets Management

Sensitive values (API secrets, database passwords) are managed via a Kubernetes Secret. You can either provide them under `secrets` in `values.yaml` (the chart creates the Secret and injects it as environment variables) or use an existing Secret:

```yaml
# Use an existing secret containing PLIKD_GOOGLE_API_SECRET, etc.
secrets:
  existingSecret: "my-custom-plik-secret"
```

> [!WARNING]
> Values under `plikd` are stored in a ConfigMap, in plain text. Don't put secrets there.

The following environment variables are supported for secret injection:

| Environment Variable | Values Key |
|---------------------|------------|
| `PLIKD_GOOGLE_API_SECRET` | `secrets.googleApiSecret` |
| `PLIKD_GIT_HUB_API_SECRET` | `secrets.githubApiSecret` |
| `PLIKD_OVH_API_KEY` | `secrets.ovhApiKey` |
| `PLIKD_OVH_API_SECRET` | `secrets.ovhApiSecret` |
| `PLIKD_OIDC_CLIENT_SECRET` | `secrets.oidcClientSecret` |
| `PLIKD_DEFAULT_ADMIN_PASSWORD` | `secrets.defaultAdminPassword` |
| `PLIKD_WEBHOOK_URL` | `secrets.webhookUrl` |
| `PLIKD_DATA_BACKEND_CONFIG` | `secrets.dataBackend`, as JSON. Merged with `plikd.DataBackendConfig` |
| `PLIKD_METADATA_BACKEND_CONFIG` | `secrets.metadataBackend`, as JSON. Merged with `plikd.MetadataBackendConfig` |

## Service and Ingress

The service is exposed via a `ClusterIP` by default. You can configure an `Ingress` in `values.yaml`.

```yaml
ingress:
  enabled: true
  className: nginx
  hosts:
    - host: plik.example.com
      paths:
        - path: /
          pathType: ImplementationSpecific
  tls:
    - secretName: plik-tls
      hosts:
        - plik.example.com
```

## Upgrading

When upgrading the chart, use:

```bash
helm repo update
helm upgrade plik plik/plik
```
