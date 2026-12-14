# e-commerce

Go backend for an e-commerce app, split into two services. Each service is its
own Go module with its own `go.mod`, database, and `.env`.

| Service | Module | Port (default) | Responsibility |
| --- | --- | --- | --- |
| [`user-service`](user-service) | `user-service` | `8080` | Accounts, auth, roles, profile, email worker |
| [`product-service`](product-service) | `product-service` | `8080` | Categories, products, variants, image upload |

Both default to `8080`, so run them with different `APP_PORT` values.

## Requirements

- Go 1.25+ (`user-service` builds with 1.25.7, `product-service` with 1.27.1)
- PostgreSQL
- Redis (`user-service` keeps JWT sessions here; `product-service` validates against it)
- RabbitMQ and SMTP (`user-service` worker only)
- A Supabase Storage bucket (image upload)

## Running a service

```bash
cd user-service        # or product-service
cp .env.example .env
$EDITOR .env
go run . start
```

Migrations run automatically at startup ([`config/database.go`](product-service/config/database.go)):
`goose.Up` applies every pending file in `migrations/`, and product-service then
seeds categories.

Environment keys are read from `.env` by viper. Missing values are not validated
at startup, so a missing database or Redis setting shows up as a connection error
or a misleading `401`.

## Commands

`user-service`:

```bash
go run . start    # HTTP API
go run . worker   # SMTP consumer for the email_verification and forgot-password queues
```

`product-service`:

```bash
go run . start    # HTTP API
```

## API

Public routes need no token. `*/admin/*` routes need an `Authorization: Bearer <token>`
header from `user-service` and the `Super Admin` role.

`user-service`:

```text
POST   /signin
POST   /signup
POST   /forgot-password
GET    /verify-account
PUT    /update-password

GET    /profile
PUT    /profile
POST   /auth/profile/image-upload

GET    /admin/roles
POST   /admin/roles
GET    /admin/roles/:id
PUT    /admin/roles/:id
DELETE /admin/roles/:id
GET    /admin/customers
POST   /admin/customers
GET    /admin/customers/{id}
PUT    /admin/customers/{id}
DELETE /admin/customers/{id}
```

`product-service`:

```text
GET    /products                  # published rows only
GET    /products/:id

GET    /categories
GET    /categories/:slug
POST   /categories
PUT    /categories/:slug
DELETE /categories/:slug

GET    /admin/products            # any status, filters from query string
GET    /admin/products/:id
POST   /admin/products
PUT    /admin/products/:id
DELETE /admin/products/:id
POST   /admin/products/images     # multipart field: photo
```

## Conventions

- Errors are logged once, at the layer that produced them, with a tag that names
  the exact branch: `[<Type><Layer>-<n>] <Method>: <detail>`. See
  [`product-service/.claude/CLAUDE.md`](product-service/.claude/CLAUDE.md).
- Handlers answer with `response.DefaultResponse` and map domain errors from
  `apperror` to their HTTP status; `respondError` does not log again.
- Product updates treat `details` as a full replacement: an omitted `details`
  leaves variants untouched, an empty list deletes them, and an existing
  variant is matched by its `id`.

## Working on a branch

`main` is protected by a pre-push hook. Work on a branch and open a pull request:

```bash
git switch -c feat/my-change
git commit -am "feat: my change"
git pushpr
```

`git pushpr` ([`scripts/push-pr.sh`](scripts/push-pr.sh)) pushes the branch and
creates a pull request if the branch does not have one yet. A direct
`git push` to `main` is rejected unless you pass `--no-verify`.
The hook lives in `.git/hooks/pre-push`, so a fresh clone needs it copied before
the same guard applies.
