# Goals Hub: project guide

Status: The application, its tests, the container image, CI, and the Terraform are complete.
Publishing and deploying to AWS are opt-in and have not been run from CI.

Date: 2026-12-04.

Goals Hub is a small social site where people share life goals. Users sign in with Google, fill
in a profile, post updates about their aspirations, and cheer, comment on, and follow each other.
Administrators can ban users.

## Table of contents

- [1. Scope](#1-scope)
- [2. How the application works](#2-how-the-application-works)
- [3. Pages and routes](#3-pages-and-routes)
- [4. Data model](#4-data-model)
- [5. Security](#5-security)
- [6. Testing](#6-testing)
- [7. Build and deployment](#7-build-and-deployment)
- [8. Later work](#8-later-work)

## 1. Scope

The application:

- Signs users in with Google and creates an account with a random `user_xxxxxxxx` username on
  first sign-in, then asks them to choose their own.
- Lets users edit their profile: username, display name, bio, link, life aspirations, and
  things they like to do.
- Lets users post, edit, and delete updates, with likes ("cheers"), nested comments, and follows.
- Shows a homepage, a community page, public profiles, and a permanent link for each update.
- Lets administrators ban and unban users. A banned user can't use signed-in pages, and their
  updates and comments are hidden.
- Serves terms, privacy, and community guidelines pages, and a `/healthz` endpoint.

It has no search, notifications, or image uploads: profile pictures come from Google.

## 2. How the application works

One binary, `goals-hub`, with three commands: `serve` (the default), `migrate`, and
`healthcheck`. The templates, static files, and migrations are embedded, so the container
image holds nothing else.

| Package | Role |
| --- | --- |
| `internal/config` | Reads and validates every setting at start-up and reports all problems at once |
| `internal/model` | Plain types and the logic that needs no database |
| `internal/store` | The only package with SQL. Handlers see it through the `handler.Store` interface |
| `internal/auth` | `Provider` (Google) and `Sessions` (the cookie) |
| `internal/handler` | The router, middleware, and handlers |
| `internal/view` | Parses the templates once, renders them into a buffer, and serves `/static/` |

Details worth knowing:

- Dependencies are passed in, never global. `cmd/goals-hub/serve.go` is the only place that
  builds the real database, session, and Google objects. Tests build the same handler with an
  in-memory store and a fake identity provider.
- Requests go through, from the outside in: request ID, panic recovery, access log, security
  headers, cross-origin protection, and a 1 MiB body limit. Signed-in routes add `requireUser`,
  and administrator routes add `requireAdmin`.
- The router answers a known path with the wrong method with `405` and an `Allow` header, and
  an unknown path with the HTML 404 page.
- Pages are rendered into a buffer first, so a template error produces a clean 500 page and
  never a half-written page. Errors are logged with the request ID, and the page shows only
  that ID.
- The server has read and write timeouts, and on `SIGTERM` it stops accepting connections and
  finishes the requests in flight before it exits.

Configuration comes from environment variables:

| Variable | Used for |
| --- | --- |
| `POSTGRES_URL` | PostgreSQL connection string |
| `SESSION_SECRET` | At least 32 characters. Two keys are derived from it: one signs the cookie and one encrypts it |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | The Google OAuth client |
| `GOOGLE_REDIRECT_URL` | The OAuth callback. Its scheme also decides whether cookies are `Secure`, and its origin is trusted for cross-origin checks |
| `PORT` | Port to listen on (default `8080`) |
| `LOG_FORMAT` | `text` (default) or `json` |

## 3. Pages and routes

| Path | Access | What it does |
| --- | --- | --- |
| `GET /` | Anyone | Homepage |
| `GET /browse` | Anyone | Members and latest updates |
| `GET /users/{username}` | Anyone | Public profile with paged updates |
| `GET /update/{id}` | Anyone | One update with its comments |
| `GET /terms`, `/privacy`, `/community-guidelines` | Anyone | Text pages |
| `GET /healthz` | Anyone | `200` if the database answers, otherwise `503` |
| `GET /static/...` | Anyone | CSS and JavaScript, cached for a year under a content-hash URL |
| `GET /auth/google/login`, `GET /auth/google/callback` | Anyone | Sign in |
| `POST /auth/logout` | Anyone | Sign out |
| `GET /profile` | Signed in | Your profile |
| `GET`, `POST /profile/edit` | Signed in | Edit your profile |
| `POST /aspiration-update` | Signed in | Post an update |
| `GET`, `POST /aspiration-update/edit/{id}` | Owner | Edit an update |
| `POST /aspiration-update/delete/{id}` | Owner | Delete an update with its comments and likes |
| `POST /like`, `/unlike`, `/follow`, `/unfollow` | Signed in | JSON endpoints used by the page's JavaScript |
| `POST /comment/add` | Signed in | Add a comment or a reply |
| `POST /admin/ban-user`, `/admin/unban-user` | Administrator | Ban or unban a user |

## 4. Data model

The goose migration in `migrations/` creates these tables:

| Table | Columns | Notes |
| --- | --- | --- |
| `users` | `id`, `email` (unique), `username` (unique), `display_name`, `bio`, `bio_link`, `profile_image_url`, `life_aspirations`, `things_i_like_to_do`, `created_at`, `is_logged_in`, `is_banned` | Created on first Google sign-in |
| `administrators` | `id`, `email` (unique), `username` (unique) | Rows are added by hand with SQL |
| `aspiration_updates` | `id`, `user_id`, `content`, `created_at` | A user's posts |
| `likes` | `id`, `user_id`, `update_id`, `created_at` | One like per user per update |
| `followers` | `follower_id`, `followed_id`, `created_at` | Primary key on both IDs |
| `comments` | `id`, `update_id`, `user_id`, `parent_id`, `content`, `created_at` | `parent_id` makes replies nest |

Foreign keys have no `ON DELETE` actions, so deleting an update removes its comments and likes
in one transaction, after checking that the user owns it. Migrations run with
`goals-hub migrate`, so the image needs no separate tool.

## 5. Security

| Concern | How it is handled |
| --- | --- |
| Session cookie | Signed and encrypted (AES-256 and HMAC-SHA256, keys derived from `SESSION_SECRET`), `HttpOnly`, `SameSite=Lax`, `Secure` over HTTPS |
| Forged sign-in | A random OAuth `state` is stored in the cookie and compared in the callback; Google must report the email as verified |
| Cross-site requests | `http.CrossOriginProtection` rejects non-safe requests that browsers mark cross-site. Everything that changes data is `POST` |
| Injection and XSS | Parameterized SQL only; `html/template` escapes output; the Content-Security-Policy allows only the site's own scripts and styles, and there are none inline |
| Ownership | Edit and delete check the owner in the same statement or transaction as the change |
| Information leaks | Users see generic error pages with a request ID; SQL errors stay in the log |
| Container | Distroless, non-root user `65532`, read-only root file system in ECS |
| Secrets | Never in the repository or the image: `.env` is ignored, and AWS secrets live in SSM Parameter Store |

## 6. Testing

`go test ./...` runs everything. Tests that need PostgreSQL create their own schema in the
database named by `TEST_DATABASE_URL` and skip when it is not set; `make test-integration` runs
them against the Compose database.

- `internal/model`, `internal/config`, `internal/auth`, `internal/view`: unit tests, including a
  Google token and user-info exchange against a fake server.
- `internal/handler`: `httptest` tests of every route with an in-memory store. They cover
  access control, cross-site requests, ownership, error pages, security headers, and the
  absence of inline scripts and styles.
- `internal/store`: PostgreSQL tests, including concurrent first sign-ins and the delete
  transaction.
- `cmd/goals-hub`: the commands, and a start-then-shutdown test of the real server.

## 7. Build and deployment

| Component | Output |
| --- | --- |
| Binary | `make build` writes `bin/goals-hub` for your own system |
| Image | A two-stage `Dockerfile`: build with Go 1.26 on Alpine, run on distroless. About 22 MB, with a built-in health check |
| Local stack | `docker-compose.yml`: PostgreSQL, a one-shot `migrate` service, and the app |
| CI | `.github/workflows/ci.yaml`: lint, tests with PostgreSQL, and a Compose smoke test of the image on every push and pull request. `publish` and `deploy` jobs are opt-in through repository variables |
| Infrastructure | `terraform/`, with its own `terraform.yaml` workflow. See [`terraform/README.md`](../terraform/README.md) |

## 8. Later work

- Profile picture uploads to S3.
- Notifications for new followers, likes, and comments.
- Search for users and updates.
- An administrator page for managing banned users.
- Rate limiting on sign-in and posting.
- GitHub OIDC instead of stored AWS keys.
- Dashboards and alarms in CloudWatch.
