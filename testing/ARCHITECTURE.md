# Architecture — Testing (`testing/`)

> Runs the tests of the server with real databases, storage and login provider, in Docker. For the whole system, see the root [ARCHITECTURE.md](../ARCHITECTURE.md).

---

## Run the Tests

```bash
make test-backends                                       # All of them
make test-backend postgres                               # One of them
testing/test_backends.sh postgres TestMigrations         # The tests with this name only
DOCKER_VERSION=17 testing/test_backends.sh postgres      # Another version of the image, latest by default
```

Each folder has a `plikd.cfg`, with the address of the container, and a `run.sh` that starts it. To add a backend, copy a folder and add its name to `test_backends.sh`, and to `run_tests` in `utils.sh` for a database or a storage.

`run.sh test` starts a new container, then runs the Go tests with `PLIKD_CONFIG` set to this `plikd.cfg`:

- The [end-to-end tests](../plik/ARCHITECTURE.md#e2e-test-suite) of `plik/`, and the tests of `server/server`.
- The tests of `server/metadata`, for a database. They also write the dumps of a new migration: see [Add a Column or a Table](../server/ARCHITECTURE.md#add-a-column-or-a-table).
- The tests of `server/data/s3` or `server/data/swift`, for their storage.

## Traps

- **The container keeps running after the tests.** Stop it with `testing/postgres/run.sh stop`. To try Plik by hand, `run.sh start` only starts the container.
- `make test` skips the tests that need a real storage.
- Google Cloud Storage has no container, so **no automatic test checks it**. Run its tests by hand with a real bucket: `PLIKD_CONFIG=/path/to/plikd.cfg go test ./server/data/gcs`.
- `mssql/` is not used. Microsoft SQL Server isn't supported: the name of the column `user` is a reserved word there.
- Keycloak only runs the tests of the OIDC login. See [testing/keycloak/ARCHITECTURE.md](https://github.com/root-gg/plik/blob/master/testing/keycloak/ARCHITECTURE.md).
