# FD Service

"Goals", a small social site for sharing life goals, taken from development to
production on AWS. Users sign in with Google, post updates about their
aspirations, and like, comment on, and follow each other. Built with Go,
PostgreSQL, and server-rendered HTML, and deployed with Docker, GitHub
Actions, Amazon ECR, and Terraform for Amazon ECS, RDS, and CloudFront.

The Go application comes from the Frontend Masters course
[Fullstack Deployment: From Containers to Production AWS](https://frontendmasters.com/courses/fullstack-deployment).
This repository holds my work through the course: the container image, the CI
pipeline, and the AWS infrastructure.

The [project guide](docs/fd-service.md) describes the scope, architecture,
routes, data model, and deployment. The
[development plan](docs/development-plan.md) lists known issues and next steps.

## Install

Requirements:

- Go 1.24 or later.
- [Docker Engine](https://docs.docker.com/engine/) with the Compose plugin, to
  run PostgreSQL. The Compose file uses host networking, which Docker Desktop
  supports only after you turn on **Enable host networking** under
  **Settings > Resources > Network**.
- [goose](https://github.com/pressly/goose) for migrations:
  `go install github.com/pressly/goose/v3/cmd/goose@latest`. If the shell
  can't find `goose`, add `$HOME/go/bin` to your `PATH`.
- A Google OAuth client:
  1. In the [Google Cloud Console](https://console.cloud.google.com/apis/credentials),
     go to **APIs & Services > Credentials** and create an **OAuth client ID**
     of type **Web application**. Set up the consent screen if asked.
  2. Add `http://localhost:8080/auth/google/callback` to **Authorized redirect
     URIs**.
  3. Copy the client ID and client secret for the next step.

## Quick start

Start PostgreSQL, set your settings, and create the tables:

```sh
make up
cp .env.example .env
```

Fill in `.env`:

```sh
export GOOGLE_CLIENT_ID=<your client ID>
export GOOGLE_CLIENT_SECRET=<your client secret>
export GOOGLE_REDIRECT_URL=http://localhost:8080/auth/google/callback
export POSTGRES_URL=postgres://postgres:password@localhost:5432/postgres?sslmode=disable
export GOOSE_DRIVER=postgres
export GOOSE_DBSTRING=$POSTGRES_URL
```

Load it, run the migrations, and start the app:

```sh
source .env
make migrate
make start
```

Open [http://localhost:8080](http://localhost:8080) and sign in with Google.
To make yourself an administrator, open a database shell with
`docker compose exec postgres psql -U postgres` and run:

```sql
INSERT INTO administrators (email, username)
SELECT email, username FROM users WHERE email = 'you@example.com';
```

## Commands

| Command | What it does |
| --- | --- |
| `make up` | Recreate the local PostgreSQL container, deleting its data |
| `make down` | Stop PostgreSQL and delete its data |
| `make migrate` | Apply the migrations in `app/migrations/` |
| `make migrate-status` | Show which migrations have run |
| `make build` | Build the `goals` binary |
| `make start` | Build and run the app on port 8080 |
| `make build-image` | Build the Docker image for `linux/amd64` |
| `make build-image-push` | Sign in to Amazon ECR, then build and push the image tagged with the commit SHA |
| `make build-image-migrate` | Wait for the database, then run the migrations from inside the image |
| `make BUILD_TAG=staging build-image-promote` | Tag the commit's image as `staging` and push the tag |

The image commands need AWS credentials and the account and region set at the
top of the `Makefile`.

## Deployment

On every push to `main` and every pull request,
[GitHub Actions](.github/workflows/build-and-deploy.yaml) builds the image,
pushes it to Amazon ECR, starts PostgreSQL, and runs the migrations from the
image. The workflow needs the repository secrets `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY` and the variable `AWS_DEFAULT_REGION`.

The AWS infrastructure is written in Terraform on the
[`workshop`](https://github.com/adkham01/fd-service/tree/workshop) branch: a
VPC with a bastion host, PostgreSQL on RDS, an ECS cluster on EC2 Spot
instances behind an internal load balancer and CloudFront, and the service with
its secrets in SSM Parameter Store. Merging it into `main` and turning on the
deploy job are steps 3 and 5 of the
[development plan](docs/development-plan.md).

## When something goes wrong

| You see | It means |
| --- | --- |
| `GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, and GOOGLE_REDIRECT_URL environment variables must be set` | `.env` isn't loaded; run `source .env` in this terminal |
| `POSTGRES_URL environment variable must be set` | Same as above, or `POSTGRES_URL` is missing from `.env` |
| `connection refused` on startup | PostgreSQL isn't running; run `make up`. On Docker Desktop, turn on host networking |
| `relation "users" does not exist` | The migrations haven't run; run `make migrate` |
| Google shows `redirect_uri_mismatch` | The redirect URI in the Google client doesn't match `GOOGLE_REDIRECT_URL` exactly |
| `goose: command not found` | Add `$HOME/go/bin` to your `PATH` |
| `address already in use` | Another process uses port 8080; the port can't be changed yet |

## Develop

| Path | What |
| --- | --- |
| `main.go` | The whole app: configuration, OAuth, sessions, routes, and handlers |
| `templates/` | HTML pages |
| `static/` | CSS and JavaScript |
| `app/migrations/` | goose SQL migrations |
| `Dockerfile` | Two-stage image with the app, goose, and the migrations |
| `docker-compose.yml` | Local PostgreSQL |
| `Makefile` | Build, image, migration, and local database commands |
| `.github/workflows/` | CI that builds, pushes, and migration-tests the image |
| `docs/fd-service.md` | Scope, architecture, routes, data model, and deployment |
| `docs/development-plan.md` | Known issues and planned steps |

## Credits

The application code is from the Frontend Masters course
[Fullstack Deployment: From Containers to Production AWS](https://frontendmasters.com/courses/fullstack-deployment)
from the repository
[ALT-F4-LLC/fem-fd-service](https://github.com/ALT-F4-LLC/fem-fd-service).
The course's original README states that the code is proprietary and all rights
are reserved.
