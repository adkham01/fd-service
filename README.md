# Goals Hub

A small social site for sharing life goals. People sign in with Google, write down their
aspirations, post progress updates, and cheer, comment on, and follow each other. It is a Go
web application with server-rendered pages and PostgreSQL, packaged as a 22 MB container image,
with Terraform for running it on AWS and GitHub Actions for CI.

![The Goals Hub homepage](docs/screenshots/overview.png)

![An update with its comments](docs/screenshots/thread.png)

- **Go 1.26**, standard `net/http` with the Go 1.22 router, `html/template`, `log/slog`.
- **PostgreSQL** through `database/sql` and `lib/pq`, migrations with goose built into the binary.
- **Security**: encrypted and signed session cookie, OAuth state check, same-origin protection
  for every state-changing request, strict Content-Security-Policy, no raw errors shown to users.
- **Tests**: unit tests, handler tests with `httptest`, and PostgreSQL integration tests; about 90% coverage.
- **Delivery**: multi-stage Docker build to a distroless non-root image, Docker Compose,
  GitHub Actions (lint, test, image smoke test, opt-in publish and deploy), Terraform for
  ECS on EC2 Spot, RDS, and CloudFront.

The [project guide](docs/goals-hub.md) describes the architecture, routes, and data model.

## Install

- [Go](https://go.dev/dl/) 1.26 or later.
- [Docker](https://docs.docker.com/engine/) with the Compose plugin, for PostgreSQL and the image.
- A Google OAuth client:
  1. In the [Google Cloud console](https://console.cloud.google.com/apis/credentials), go to
     **APIs & Services > Credentials** and create an **OAuth client ID** of type **Web application**.
  2. Add `http://localhost:8080/auth/google/callback` to **Authorized redirect URIs**.
  3. Keep the client ID and client secret for the next step.

## Quick start

```sh
cp .env.example .env
```

Fill in `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, and `SESSION_SECRET` in `.env`
(`openssl rand -base64 48` makes a good secret). Then run everything in Docker:

```sh
make up
```

Open [http://localhost:8080](http://localhost:8080) and sign in with Google. To see the site
with demo people and updates first, run `make seed`. If port 8080 is taken, set `APP_PORT` in
`.env` and use the same port in `GOOGLE_REDIRECT_URL`.

To work on the code, run only the database and start the app yourself:

```sh
make db migrate run
```

To make yourself an administrator, who can ban users from their profile page:

```sh
make psql
```

```sql
INSERT INTO administrators (email, username)
SELECT email, username FROM users WHERE email = 'you@example.com';
```

## Commands

Run `make` to list every task.

| Command | What it does |
| --- | --- |
| `make up` / `make down` | Start or stop PostgreSQL, the migrations, and the app in Docker |
| `make reset` | Stop everything and delete the database volume |
| `make db` | Start only PostgreSQL |
| `make migrate` / `make migrate-status` | Apply or list the database migrations |
| `make seed` | Replace the local data with demo data |
| `make run` | Run the server with `go run` |
| `make test` | Run the tests that need no database |
| `make test-integration` | Run all tests, including the PostgreSQL ones (needs `make db`) |
| `make cover` | Write `coverage.out` and print the total |
| `make lint` | Run golangci-lint, through Docker if it isn't installed |
| `make tf-check` | Check the Terraform through Docker: format, validate, mocked plan |
| `make publish` / `make promote` / `make deploy` | Push the image to ECR, tag it for `staging`, and deploy it (needs AWS) |

## Deployment

[`terraform/`](terraform/README.md) builds a `staging` environment on AWS: a VPC, an RDS
PostgreSQL database, an ECS cluster on Spot instances behind an internal load balancer, and a
CloudFront distribution that serves the site over HTTPS. [`ci.yaml`](.github/workflows/ci.yaml)
checks every pull request. Publishing the image and deploying it are off until you set the
repository variables `PUBLISH_IMAGE` and `DEPLOY_ENABLED`, so a push never changes AWS by accident.

## When something goes wrong

| You see | It means |
| --- | --- |
| `invalid configuration: missing environment variables: ...` | `.env` isn't filled in. `make run` and Docker Compose read it; with plain `go run`, export the variables first |
| `SESSION_SECRET must be at least 32 characters` | Generate one with `openssl rand -base64 48` |
| `connect to database` fails on start | PostgreSQL isn't running. Run `make db` |
| `relation "users" does not exist` | The migrations haven't run. Run `make migrate` |
| Google shows `redirect_uri_mismatch` | The redirect URI in the Google client must match `GOOGLE_REDIRECT_URL` exactly, port included |
| `port is already allocated` or `address already in use` | Another program uses port 8080. Set `APP_PORT` (Docker) or `PORT` (`make run`) in `.env` and change the port in `GOOGLE_REDIRECT_URL` too |
| Database tests are skipped | Set `TEST_DATABASE_URL`, or run `make test-integration` |

## Develop

| Path | What |
| --- | --- |
| `cmd/goals-hub/` | The binary: `serve`, `migrate`, and `healthcheck` commands |
| `internal/config/` | Settings from environment variables |
| `internal/model/` | Data types and the logic that needs no database: comment trees, paging, profile validation |
| `internal/store/` | All SQL, and the migration runner |
| `internal/auth/` | Google sign-in and the session cookie |
| `internal/handler/` | Routes, middleware, and page handlers |
| `internal/view/` | Template rendering and static files |
| `web/` | Templates, CSS, JavaScript: embedded in the binary |
| `migrations/` | goose SQL migrations, embedded in the binary |
| `terraform/` | AWS infrastructure |
| `scripts/` | `seed.sql` and `deploy.sh` |
| `docs/` | The project guide |
