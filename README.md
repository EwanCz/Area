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
curl http://localhost:8080/health   # {"status":"pass"}
docker compose down               # add -v to also delete the database
```

| Service | What it is | Reachable at |
|---|---|---|
| `api` | The HTTP API described in [back/openapi.yaml](back/openapi.yaml) | `http://localhost:8080`, from this machine only; `API_PORT` in `.env` changes the port |
| `worker` | Will run the workflows; for now it only starts and waits | not exposed |
| `scheduler` | Will queue the due jobs; for now it only starts and waits | not exposed |
| `db` | PostgreSQL 16, data kept in the `db-data` volume; no back-end process uses it yet | not exposed; `docker compose exec db psql -U area -d area` |

`api`, `worker` and `scheduler` run from one image, built from [back/Dockerfile](back/Dockerfile). `docker compose up -d --scale worker=3` runs three workers. The web client and the Android application are not yet in the stack.

## Project management

How the team plans and tracks its work (Scrumban, Linear, the weekly sync): [docs/project-management.md](docs/project-management.md).

## Architecture

The decisions taken so far are in [docs/decisions/](docs/decisions/), and the question each member answers with a decision record is in [docs/architecture/questions.md](docs/architecture/questions.md).

## Selected catalogue features

The seven additional features the team selected, why, who owns each, and how to observe each criterion: [docs/catalog/](docs/catalog/README.md).
