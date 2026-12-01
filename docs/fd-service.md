# FD Service: project guide

Status: The web app runs locally against PostgreSQL, and CI builds the image,
pushes it to Amazon ECR, and runs the database migrations against it. The AWS
infrastructure is written in Terraform on the `workshop` branch but isn't
merged or deployed from `main`. Known issues and next steps are in the
[development plan](development-plan.md).

Date: 2026-12-01.

The application is "Goals", a small social site where people share life
goals. Users sign in with Google, fill in a profile, post updates about their
aspirations, and like, comment on, and follow each other. Administrators can
ban users.

The Go application comes from the Frontend Masters course
[Fullstack Deployment: From Containers to Production AWS](https://frontendmasters.com/courses/fullstack-deployment)
([original repository](https://github.com/ALT-F4-LLC/fem-fd-service)). This
repository is my work through the course: containerizing the app, building
and testing it in GitHub Actions, and deploying it to AWS with Terraform.

The stack is Go 1.24 with the standard `net/http` server, server-rendered
`html/template` pages, PostgreSQL through `lib/pq`, Google OAuth 2.0 through
`golang.org/x/oauth2`, cookie sessions from `gorilla/sessions`, and goose for
migrations. Deployment uses Docker, Amazon ECR, GitHub Actions, and Terraform
for Amazon ECS, RDS, an Application Load Balancer, and CloudFront.

## Table of contents

- [1. Scope](#1-scope)
- [2. How the application works](#2-how-the-application-works)
- [3. Pages and routes](#3-pages-and-routes)
- [4. Data model](#4-data-model)
- [5. Build and deployment](#5-build-and-deployment)
- [6. Branches](#6-branches)
- [7. Known issues and next steps](#7-known-issues-and-next-steps)

## 1. Scope

The application:

- Signs users in with Google and creates an account with a random
  `user_xxxxxxxx` username on first sign-in.
- Lets users edit their profile: username, display name, bio, bio link, life
  aspirations, and things they like to do.
- Lets users post, edit, and delete aspiration updates.
- Supports likes, nested comments, and following other users.
- Shows a homepage feed, a browse page with recent users and updates, public
  profiles, and a permanent link for each update.
- Lets administrators ban and unban users. Banned users can't use signed-in
  pages, and their comments are hidden.
- Serves terms, privacy, and community guidelines pages.

It doesn't include a health check endpoint, automated tests, search,
notifications, or image uploads (profile pictures come from Google).

## 2. How the application works

- All application code is in one file, `main.go` (about 1,500 lines). Shared
  state is held in package-level variables: the database handle, the session
  store, and the OAuth configuration.
- `main` loads and checks the configuration, connects to PostgreSQL and pings
  it, sets up OAuth and the session store, registers routes on
  `http.DefaultServeMux`, and listens on port `8080`. The port is fixed.
- Sign-in is Google OAuth 2.0 with the `userinfo.email` and
  `userinfo.profile` scopes. After the callback, the user's email is stored in
  a cookie session called `session-name`.
- `authMiddleware` reads the email from the session, rejects banned users with
  `403`, and puts the email in the request context. Pages without a session
  redirect to `/`.
- `adminAuthMiddleware` allows a request only when the session email is in the
  `administrators` table.
- Handlers run SQL directly with `database/sql`. There is no ORM or store
  layer.
- Each request parses its HTML template from `templates/` again. Static files
  are served from `static/` with an explicit content type.

Configuration comes from environment variables:

| Variable | Used for |
| --- | --- |
| `GOOGLE_CLIENT_ID` | Google OAuth client ID |
| `GOOGLE_CLIENT_SECRET` | Google OAuth client secret |
| `GOOGLE_REDIRECT_URL` | OAuth callback URL, such as `http://localhost:8080/auth/google/callback` |
| `POSTGRES_URL` | PostgreSQL connection string for the app |
| `GOOSE_DRIVER`, `GOOSE_DBSTRING` | Driver (`postgres`) and connection string for goose migrations |

The session signing key isn't configurable: it's fixed in the code. See the
[development plan](development-plan.md).

## 3. Pages and routes

| User | Flow | Main behavior |
| --- | --- | --- |
| Visitor | Browse | Homepage, recent users and updates, public profiles, update permalinks |
| Visitor | Sign in | Google sign-in; a new user is sent to the profile editor |
| User | Share progress | Post, edit, and delete aspiration updates |
| User | Interact | Like, comment and reply, follow |
| Administrator | Moderate | Ban and unban users from their public profile |

| Path | Access | What it does |
| --- | --- | --- |
| `/` | Anyone | Homepage with recent updates |
| `/browse` | Anyone | Recent users and updates |
| `/users/{username}` | Anyone | Public profile with the user's updates |
| `/update/{id}` | Anyone | One update with its comments |
| `/terms`, `/privacy`, `/community-guidelines` | Anyone | Static pages |
| `/auth/google/login` | Anyone | Redirects to Google |
| `/auth/google/callback` | Anyone | Finishes sign-in and creates the user if new |
| `/auth/logout` | Anyone | Clears the session |
| `/profile` | Signed in | Your profile and updates, paginated |
| `/profile/edit` | Signed in | Edit your profile |
| `/aspiration-update` | Signed in | Post an update |
| `/aspiration-update/edit/{id}` | Owner | Edit an update |
| `/aspiration-update/delete/{id}` | Signed in | Delete an update with its likes and comments |
| `/like`, `/unlike` | Signed in | Like or unlike an update |
| `/follow`, `/unfollow` | Signed in | Follow or unfollow a user |
| `/comment/add` | Signed in | Add a comment or reply (`POST`) |
| `/admin/ban-user`, `/admin/unban-user` | Administrator | Ban or unban a user (`POST`) |
| `/static/...` | Anyone | CSS and JavaScript |

## 4. Data model

The goose migration in `app/migrations/` creates these tables:

| Table | Columns | Notes |
| --- | --- | --- |
| `users` | `id`, `email` (unique), `username` (unique), `display_name`, `bio`, `bio_link`, `profile_image_url`, `life_aspirations`, `things_i_like_to_do`, `created_at`, `is_logged_in`, `is_banned` | Created on first Google sign-in |
| `administrators` | `id`, `email` (unique), `username` (unique) | Rows are added by hand with SQL |
| `aspiration_updates` | `id`, `user_id`, `content`, `created_at` | A user's posts |
| `likes` | `id`, `user_id`, `update_id`, `created_at` | One like per user per update |
| `followers` | `follower_id`, `followed_id`, `created_at` | Primary key on both IDs |
| `comments` | `id`, `update_id`, `user_id`, `parent_id`, `content`, `created_at` | `parent_id` makes replies nest |

Foreign keys have no `ON DELETE` actions, so the delete handler removes an
update's comments and likes first.

## 5. Build and deployment

| Component | Output |
| --- | --- |
| Binary | `goals` from `make build` |
| Image | Two-stage `Dockerfile`: builds the binary and goose on `golang:1.24.2-alpine`, then runs on `alpine` with goose, `dockerize`, the migrations, templates, and static files |
| Local database | `docker-compose.yml`: PostgreSQL on host networking, port `5432` |
| CI | `.github/workflows/build-and-deploy.yaml` on pushes to `main` and on pull requests |
| Infrastructure | Terraform in `terraform/` on the `workshop` branch |

The CI workflow:

1. **build** signs in to AWS with repository secrets, builds the image with
   `make build-image-push`, and pushes it to ECR tagged with the commit SHA.
2. **test** pulls that image, starts PostgreSQL with `make up`, and runs
   `make build-image-migrate`. That waits for the database with `dockerize`,
   then runs goose `status`, `validate`, and `up` inside the image.
3. **deploy** promotes the image to the `production` tag. This job is
   commented out.

The Terraform on the `workshop` branch builds a `staging` environment in
`us-east-1`, with state in an S3 bucket:

| Module | Creates |
| --- | --- |
| `network` | VPC `10.0.0.0/16` across three availability zones with public, private, and database subnets; security groups; a bastion host that only allows listed IP addresses |
| `database` | PostgreSQL 17 on RDS (`db.t4g.micro`), not publicly accessible, with its password in SSM Parameter Store |
| `cluster` | ECS cluster on EC2 Spot instances (`t3a.medium`) in an Auto Scaling group, an internal Application Load Balancer, and a CloudFront distribution in front of it through a VPC origin, redirecting HTTP to HTTPS |
| `service` | ECS task definition and service on port `8080`, secrets from SSM Parameter Store, a CloudWatch log group, IAM roles, and a load balancer target group |
| `environment` | Puts the modules together for one environment, and sets `GOOGLE_REDIRECT_URL` to the CloudFront domain |

Also on `workshop`, a `terraform.yaml` workflow runs `fmt`, `validate`, and
`plan`, then `apply` in the `prod` GitHub environment. `deploy.sh` runs the
migrations as a one-off ECS task, then forces a new deployment of the service
and waits until it's stable.

## 6. Branches

| Branch | Compared with `main` |
| --- | --- |
| `stage-01-start-up` | Fully merged |
| `stage-02-growth` | Only merge commits; no file changes |
| `stage-03-scale` | One whitespace change in the CI workflow |
| `workshop` | Terraform, the Terraform workflow, `deploy.sh`, and `terraform/destroy.sh` |

## 7. Known issues and next steps

The [development plan](development-plan.md) lists the known issues and the
steps to merge the branches, fix security problems, restructure `main.go`, and
get the service running on AWS.
