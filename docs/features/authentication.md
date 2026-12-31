# Authentication

Plik supports multiple login providers. Enable with:

```toml
FeatureAuthentication = "enabled"   # Opt-in
# or
FeatureAuthentication = "forced"    # All uploads require auth
```

After a Google, GitHub, OVH or OIDC login, the provider sends users back to Plik:

- With `PlikDomain`, for example `https://plik.example.com`, always to this address. Users who open Plik at another address must log in twice: the first login only opens the login page at this address.
- Without it, to the address where Plik is open. Declare each address at Google, GitHub or your OIDC provider. This needs the `Referer` header: if your proxy removes it, set `PlikDomain`.

With `PlikDomain` in `https://`, users can only log in over HTTPS.

## Local Accounts

Create users via the server CLI:

```bash
./plikd --config ./plikd.cfg user create --login root --name Admin --admin
# Generated password for user root is 08ybEyh2KkiMho8dzpdQaJZm78HmvWGC
```

For Docker or Kubernetes deployments, you can instead provision a local admin user automatically on first startup via config:

```toml
FeatureAuthentication = "enabled"   # Required — DefaultAdminLogin requires authentication to be enabled
DefaultAdminLogin    = "admin"
DefaultAdminPassword = "s3cr3tpass"   # Optional: auto-generated and logged if omitted
```

Or equivalently via environment variables:

```bash
PLIKD_FEATURE_AUTHENTICATION=enabled
PLIKD_DEFAULT_ADMIN_LOGIN=admin
PLIKD_DEFAULT_ADMIN_PASSWORD=s3cr3tpass
```

This is idempotent — if the user already exists it is left untouched. In Kubernetes/Helm, set `plikd.DefaultAdminLogin` in `values.yaml` and put the password in `secrets.defaultAdminPassword` so it is stored in a Secret rather than the ConfigMap.

> [!WARNING]
> This feature is intended for **bootstrap and troubleshooting** only. For production deployments, change the admin password as soon as possible, or grant admin permissions to a real user account via the web UI or `plikd user update --admin` CLI command instead.

## Google OAuth

1. Create an application in the [Google Developer Console](https://console.developers.google.com)
2. Get your Client ID and Client Secret
3. Whitelist the redirect URL: `https://yourdomain/auth/google/callback`

Plik sends **PKCE S256** automatically — no extra configuration needed.

```toml
GoogleApiClientID = "your-client-id"
GoogleApiSecret = "your-client-secret"
GoogleValidDomains = ["company.com"]  # Optional: restrict to email domains
```

## GitHub

1. Create an OAuth App in [GitHub Developer Settings](https://github.com/settings/developers)
2. Set the callback URL to `https://yourdomain/auth/github/callback`

Plik sends **PKCE S256** automatically — no extra configuration needed.

```toml
GitHubApiClientID = "your-client-id"
GitHubApiSecret = "your-client-secret"
GitHubValidOrganizations = ["myorg"]  # Optional: restrict to org members
```

## OVH

1. Create an application at [OVH API](https://eu.api.ovh.com/createApp/)
2. Get your Application Key and Secret

```toml
OvhApiKey = "your-app-key"
OvhApiSecret = "your-app-secret"
OvhApiEndpoint = "https://eu.api.ovh.com/1.0"  # Optional, defaults to EU
```

Users should only authorize an OVH login that they started themselves: the person who started it gets logged in to Plik as them.

## OpenID Connect (OIDC)

Works with any OIDC provider (Keycloak, Authentik, Dex, Kanidm, etc.).

Plik uses **PKCE (Proof Key for Code Exchange, S256)** automatically for every OIDC login — no extra configuration required. This is required by providers that enforce PKCE (e.g. Kanidm) and is harmlessly ignored by providers that do not.

1. Create a client application in your OIDC provider
2. Set redirect URI to `https://yourdomain/auth/oidc/callback`

```toml
OIDCClientID = "plik"
OIDCClientSecret = "your-secret"
OIDCProviderURL = "https://keycloak.example.com/realms/myrealm"
OIDCProviderName = "Keycloak"           # Optional: login button label
OIDCValidDomains = ["company.com"]      # Optional: restrict by email domain
OIDCRequireVerifiedEmail = true         # Optional: reject unverified emails (default: false)
```

Plik reads the endpoints of the provider when it starts. It doesn't start if it can't reach the provider, and must be restarted if they change.

## Renamed Accounts

Plik saves the permanent ID of a Google or GitHub account at each login:

- Someone who changes their address or their username keeps their Plik user, with its uploads and tokens. The user ID stays the first one, for example `github:jane`.
- If the old address or username is then given to someone else, Plik refuses this new owner.

If the refusal is a mistake, for example when a Google account was deleted and created again, delete the user in Plik. This also deletes their uploads and tokens. The next login creates a new user.

Before that, look at the user with `plikd user show --provider github --login jane`. If its `login` isn't `jane`, the first owner has only changed their name and still uses it.

## Session Settings

```toml
SessionTimeout = "365d"  # Session cookie lifetime (default: 365d)
```

Users need their current password to change it. Admins can set the password of another user without it. Changing the password of a local user ends all their other sessions. Their [API tokens](#api-tokens) keep working: revoke them separately.

## Disabling Local Login

When all the users log in with Google, GitHub, OVH or OIDC:

```toml
FeatureLocalLogin = "disabled"
```

This hides the login/password form and rejects local login attempts.

## API Tokens

Authenticated users can generate API tokens to authenticate the CLI client, linking uploads to the user's account for quota tracking and management.

### CLI login (recommended)

The easiest way to get a token for the CLI:

```bash
plik --login
```

This opens your browser, lets you approve the login, and automatically saves the token to `~/.plikrc`. See the [CLI client documentation](/features/cli-client#cli-login) for details.

Only approve a login that you started yourself: the person who started it gets a token for your account.

### Manual token

You can also create tokens manually in the web UI or via the API. Tokens are sent via the `X-PlikToken` header or configured in `.plikrc`:

```toml
Token = "plik_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
```

## Disabling API Tokens

Set `FeatureApiTokens = "disabled"` to prevent users from creating or using API tokens (`X-PlikToken` header and the CLI login are both blocked):

```toml
FeatureApiTokens = "disabled"
```

> [!NOTE]
> When `FeatureApiTokens = "disabled"` and `FeatureAuthentication = "forced"`, the CLI client download button (`FeatureClients`) is also automatically hidden since CLI clients can't authenticate without tokens.
