# FD Service: development plan

Status: The app runs locally, and CI builds, pushes, and migration-tests the
image. Step 1, removing leaked secrets, is next and must happen before anything
else, because the repository is public.

Date: 2026-12-01.

This plan lists the known issues in the current code and the steps to fix
them, restructure the app, and run it on AWS. The
[project guide](fd-service.md) describes how the application works today. The
step sizes are relative, not time estimates.

## Table of contents

- [1. Known issues](#1-known-issues)
- [2. Development plan](#2-development-plan)
- [3. Decisions and open questions](#3-decisions-and-open-questions)
- [4. Later work](#4-later-work)

## 1. Known issues

### Security

| Issue | Where | Suggested fix | Step |
| --- | --- | --- | --- |
| A Google OAuth client secret and a database password were committed and are still in the public git history | `.env` and `notes.txt` (since deleted), an older `README.md` | Rotate both, then remove them from history with `git filter-repo` | 1 |
| The session cookie is signed with the fixed key `your-secret-key`, so anyone can forge a session for any email address, including an administrator's | `initializeSessionStore` | Read a random `SESSION_SECRET` of at least 32 bytes from the environment and refuse to start without it | 2 |
| The OAuth `state` is always the string `state` and is never checked, so sign-in is open to cross-site request forgery | `googleLoginHandler`, `googleCallbackHandler` | Generate a random state per sign-in, store it in the session, and compare it in the callback | 2 |
| Deleting an update removes its comments and likes before checking ownership, so any signed-in user can wipe the comments and likes on anyone's update | `deleteAspirationUpdateHandler` | Check the owner first and roll back when the update isn't theirs | 2 |
| Delete, like, unlike, follow, and unfollow accept `GET` and have no CSRF protection, so a link or image on another site can trigger them | Those handlers | Accept only `POST` and add CSRF tokens, for example with `gorilla/csrf` | 2 |
| The session cookie has no `Secure`, `HttpOnly`, or `SameSite` settings | `initializeSessionStore` | Set them in `store.Options` | 2 |
| The callback casts Google's `email` and `picture` fields without checking, so a missing field crashes the request | `googleCallbackHandler` | Decode into a struct and check the fields | 2 |
| Error pages show internal errors, including SQL errors, to users | Most handlers (`"...: " + err.Error()`) | Log the details and show a generic message | 2 |

### Repository

| Issue | Where | Suggested fix | Step |
| --- | --- | --- | --- |
| A 14 MB Windows build of the app is committed | `goals` | Delete it and add `/goals` to `.gitignore` | 1 |
| IDE files are committed | `.idea/` | Delete them; `.gitignore` already lists `*.idea` | 3 |
| Infrastructure and deployment work lives only on the `workshop` branch, and three stage branches are left over from the course | Branches | Merge `workshop` into `main` and delete the merged branches | 3 |
| A `terraform.tfstate` file is committed on `workshop`; it's empty, but state can hold secrets | `workshop` branch | Remove it when merging and add `*.tfstate*` to `.gitignore`; the real state is in S3 | 3 |
| The Go module path still points at the course's repository | `go.mod` | Change it to `github.com/adkham01/<repo name>` | 4 |

### Code structure

| Issue | Where | Suggested fix | Step |
| --- | --- | --- | --- |
| All code is in one 1,500-line file, with shared state in package-level variables | `main.go` | Split into packages (see step 4) and pass dependencies explicitly | 4 |
| Templates are parsed again on every request | 16 `template.ParseFiles` calls | Parse all templates once at startup, embedded with `embed` | 4 |
| The port is fixed at `8080`, and the server has no timeouts or graceful shutdown | `startServer` | Read `PORT`, use an `http.Server` with timeouts, and shut down on `SIGTERM` so ECS deployments don't cut requests | 4 |
| There's no health check endpoint for the load balancer | Routes | Add `GET /health` that pings the database | 4 |
| `loadConfig` and `initializeOAuth` both read and check the same Google variables | `main.go` | Load configuration once into a struct | 4 |
| There are no tests | Whole project | Add handler tests with `httptest` and store tests against a test database | 6 |

### Deployment

| Issue | Where | Suggested fix | Step |
| --- | --- | --- | --- |
| The image is pushed to the ECR repository `fd-service-us-east-1`, but Terraform runs `fem-fd-service:staging` | `Makefile`, `terraform/module/environment/main.tf` | Use one repository name, and have CI promote the tested image to the `staging` tag | 5 |
| The migration task runs `goose -dir migrations`, but the image stores migrations in `app/migrations` | `deploy.sh` | Use `-dir app/migrations` | 5 |
| `deploy.sh` needs `ECS_CLUSTER_NAME` and `ECS_SERVICE_NAME`, but `make deploy` doesn't set them | `Makefile`, `deploy.sh` | Pass them from `make deploy`, or read them from Terraform outputs | 5 |
| The AWS account ID is hard-coded | `Makefile`, `build-and-deploy.yaml` | Read it from a GitHub variable or `aws sts get-caller-identity` | 5 |
| The deploy job is commented out, so nothing deploys after tests pass | `build-and-deploy.yaml` | Re-enable it for `main` only and run `deploy.sh` after promoting the image | 5 |
| The build job pushes to ECR on pull requests, which fails for pull requests from forks because they can't read secrets | `build-and-deploy.yaml` | Build without pushing on pull requests; push only on `main` | 5 |
| CI uses long-lived AWS access keys | Both workflows | Use GitHub OIDC with an IAM role, so no keys are stored | 5 |
| The README listed several regions (`us-east-1`, `us-west-2`, `eu-north-1`) | `README.md`, `Makefile` | Use `us-east-1` everywhere, matching Terraform | 5 |
| The runtime image uses `alpine:latest`, downloads `dockerize` at build time, and runs as root | `Dockerfile` | Pin the Alpine version, check the download's checksum, and add a non-root user | 5 |
| Local PostgreSQL uses host networking and the password `password` | `docker-compose.yml` | Use normal port mapping and read the password from `.env`; add the app as a second service | 7 |

## 2. Development plan

| Step | Delivers | Done when | Size |
| --- | --- | --- | --- |
| 1. Remove leaked secrets | New Google OAuth client secret and database password; `.env`, `notes.txt`, the old README passwords, and `goals` removed from all history | A secret scan of every branch and the full history finds nothing, and the old secrets no longer work | S |
| 2. Security fixes | `SESSION_SECRET`, OAuth state check, owner check before delete, `POST` and CSRF tokens on changes, safe cookie settings, generic error pages | A forged cookie or a cross-site request can't act as a user, and deleting another user's update changes nothing | M |
| 3. Merge branches | `workshop` merged into `main`; stage branches deleted; `.idea/` and state files removed | `main` holds the app, CI, and Terraform; it's the only branch | S |
| 4. Restructure the app | `cmd/server/main.go` with only startup code; packages under `internal/`: `config`, `database`, `auth`, `handlers`, `views`; embedded templates; `/health`; `PORT`; graceful shutdown | `main.go` is under 100 lines, templates are parsed once, and `GET /health` returns `200` | L |
| 5. Deploy to AWS | One ECR repository and region; CI that builds, tests, pushes, promotes, migrates, and deploys from `main`; GitHub OIDC; `SESSION_SECRET` in SSM; load balancer health check on `/health` | A push to `main` updates the running service on its CloudFront URL, and sign-in works there | L |
| 6. Tests in CI | `go vet`, handler tests, store tests against PostgreSQL in CI | Pull requests fail when tests fail | M |
| 7. Local development | Compose file with the app and PostgreSQL, settings in `.env`, migrations on start | `docker compose up` gives a working local site after setting the Google credentials | S |

Dependencies: step 1 comes first because the repository is public. Step 2
changes code that step 4 moves, so do step 2 first to keep the fixes easy to
review. Step 5 needs steps 3 and 4: the Terraform must be on `main`, and the
service needs `/health` and `SESSION_SECRET`. Step 6 is easier after step 4.
Step 7 is independent.

## 3. Decisions and open questions

| Question | Current proposal | Needed by |
| --- | --- | --- |
| Repository name | Rename from `fd-service` to a descriptive name; the module path and ECR repository follow it | Step 3 |
| AWS hosting | Keep the course's ECS on EC2 Spot, with an internal load balancer behind CloudFront and RDS, because it's already written; App Runner or ECS on Fargate would be simpler and cost less to leave running | Step 5 |
| Database | RDS from Terraform, or keep Supabase; RDS keeps everything in one AWS account and private network | Step 5 |
| Environments | `staging` only, or `staging` plus `production` | Step 5 |
| Running costs | The NAT gateway, RDS, EC2, and the bastion host cost money every hour; decide whether the service stays up or is created for demos with `terraform apply` and removed with `terraform/destroy.sh` | Step 5 |
| License and reuse | The course's original README says the code is proprietary; confirm the course's terms allow a public copy, and credit the course in the README | Before promoting the repository |

## 4. Later work

- Profile picture uploads to S3.
- Notifications for new followers, likes, and comments.
- Search for users and updates.
- An administrator page for listing and managing banned users.
- Rate limiting on sign-in and posting.
- Dashboards and alarms in CloudWatch.
