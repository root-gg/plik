# Keycloak OIDC Testing for Plik

Keycloak is a login provider, to test the OIDC login of Plik.

## Automatic Tests

```bash
make test-backend keycloak
```

This starts Keycloak in Docker, configures it, and runs the `TestOIDC*` tests of `plik/`. The other tests are not run: this `plikd.cfg` forces the authentication, which would break them. The script needs `jq`.

## Try It by Hand

```bash
testing/keycloak/run.sh start
make
cd server && ./plikd --config ../testing/keycloak/plikd.cfg
```

Open http://localhost:8080 and log in as `testuser` with the password `password`.

The administration of Keycloak is at http://localhost:2607, with the login `admin` and the password `admin`. Everything is in the realm `plik`.

Then stop Keycloak with `testing/keycloak/run.sh stop`.

## Traps

- **Port 8080 must be free**, also for the automatic tests: Keycloak only accepts to send users back to `localhost:8080` or `127.0.0.1:8080`.
- Keycloak refuses a login without PKCE S256 (`pkce.code.challenge.method`). Keep this setting: this is how `TestOIDCLoginBrowser` checks the PKCE of Plik.
