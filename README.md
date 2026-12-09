# AREA

## Contributing

Install the git hooks once after cloning (Conventional Commits and the commit message checks):

```bash
pre-commit install --hook-type pre-commit --hook-type commit-msg
```

## Running with Docker Compose

You need Docker with Compose. From the root of the repository:

```bash
cp .env.example .env              # then change POSTGRES_PASSWORD
docker compose up --build -d --wait
curl http://localhost:8080/api/health   # {"status":"pass"}
curl -i -X POST http://localhost:8080/api/users -H 'Content-Type: application/json' \
  -d '{"username":"tristan","email":"tristan@example.com","password":"correct horse"}'
                                  # 201 Created, the account with "confirmed":false
docker compose down               # add -v to also delete the database
```

To log in, the account must be confirmed. Confirmation by email does not exist yet, so confirm it in the database, then keep the session cookie in a file with `-c` and send it back with `-b`:

```bash
docker compose exec db psql -U area -d area -c "UPDATE users SET confirmed_at = now() WHERE username = 'tristan'"
curl -c cookies -X POST http://localhost:8080/api/sessions -H 'Content-Type: application/json' \
  -d '{"username":"tristan","password":"correct horse"}'   # 201, Set-Cookie: area_session=…
curl -b cookies http://localhost:8080/api/users/me          # 200, the account
curl -b cookies -c cookies -X DELETE http://localhost:8080/api/sessions/current   # 204
curl -b cookies http://localhost:8080/api/users/me          # 401: the session is over
```

| Service | What it is | Reachable at |
|---|---|---|
| `api` | The HTTP API described in [back/openapi.yaml](back/openapi.yaml) | `http://localhost:8080`, from this machine only; `API_PORT` in `.env` changes the port |
| `worker` | Will run the workflows; for now it connects to the database, then waits | not exposed |
| `scheduler` | Will queue the due jobs; for now it only starts and waits | not exposed |
| `db` | PostgreSQL 16, data kept in the `db-data` volume; used by `migrate`, `api` and `worker` | not exposed; `docker compose exec db psql -U area -d area` |
| `migrate` | Applies the database migrations once, then exits (status `Exited (0)` is normal) | not exposed |

`api`, `worker` and `scheduler` run from one image, built from [back/Dockerfile](back/Dockerfile). `docker compose up -d --scale worker=3` runs three workers. The web client and the Android application are not yet in the stack.

### The database

`POSTGRES_USER`, `POSTGRES_DB` and `POSTGRES_PASSWORD` of `.env` create the database the first time the volume is made; changing them later needs `docker compose down -v`. Compose builds `DATABASE_URL` from them for `api`, `worker` and `migrate`, and the same password is also given to PostgreSQL as it is written. **Use a password of letters, digits and `-` only**: with `@`, `/` or `:` in it, `docker compose up` exits with status 1 and `migrate` shows `lookup ss on 127.0.0.11:53` for the password `p@ss/w:rd`; written percent-encoded (`p%40ss%2Fw%3Ard`), it fails with `password authentication failed for user "area"`. Other characters were not tested.

`migrate` starts once `db` answers, and `api` and `worker` start only after it succeeded. If a migration fails, `docker compose up` exits with status 1, `migrate` shows `Exited (1)` and `api` and `worker` are never started. `api` and `worker` also refuse to start on a database that lacks the migrations of their build:

```bash
docker compose logs migrate        # No migration files to execute  (nothing to apply yet)
docker compose exec db psql -U area -d area -c '\dt atlas_schema_revisions.*'   # the one table Atlas keeps
```

Why it works this way, and how to observe each case: [docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md](docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md). To add a migration: [HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md#adding-a-database-migration).

## Project management

How the team plans and tracks its work (Scrumban, Linear, the weekly sync): [docs/project-management.md](docs/project-management.md).

## Architecture

The decisions taken so far are in [docs/decisions/](docs/decisions/), and the question each member answers with a decision record is in [docs/architecture/questions.md](docs/architecture/questions.md).

## Selected catalogue features

The seven additional features the team selected, why, who owns each, and how to observe each criterion: [docs/catalog/](docs/catalog/README.md).
