# TaskFlow (backend)

## 1. Overview

**TaskFlow** is a task-management HTTP API: users register and log in, create **projects**, add **tasks**, and assign work. This repository implements the **backend engineer** scope: a **Go** service with **PostgreSQL**, **JWT** authentication, **SQL migrations** (golang-migrate), and **Docker Compose** for Postgres + API.

There is **no React app** in this submission (not required for the backend role). Use the **Postman collection** under `api/postman/` or the **integration tests** under `backend/internal/integration/` to exercise the API.

## 2. Architecture decisions

- **Go + chi** for a small, explicit router with middleware (JWT, recover, timeouts). No heavy framework; handlers stay thin and delegate to a **store** package built on **pgxpool**.
- **PostgreSQL** with explicit **up/down migrations** (no ORM auto-migrate). A `creator_id` column on `tasks` supports the rule that only the **project owner** or **task creator** may delete a task.
- **Project visibility**: a user sees projects they **own**, or where they appear as **assignee** or **creator** on any task—matching “owns or has tasks in.”
- **JWT** (HS256, 24h) carries `user_id` and `email` in claims; the signing secret is **only** read from `JWT_SECRET` (never embedded in code).
- **Passwords**: bcrypt with cost **12** (assignment minimum).
- **Migrations on startup**: the API runs `migrate up` before serving so `docker compose up` works with no manual migration step.
- **Bonus**: pagination on `GET /projects` and `GET /projects/:id/tasks`, `GET /projects/:id/stats`, and optional integration tests when `TEST_DATABASE_URL` is set.

**Intentionally omitted**: refresh tokens, refresh-token rotation, rate limiting, OpenAPI code generation, and a frontend—these would be next steps for production.

## 3. Running locally

Assume **Docker** is installed and the Docker daemon is running.

```bash
git clone <your-repo-url>
cd taskflow-shashank-saurabh
cp .env.example .env
# Optional: set JWT_SECRET to a long random string (must be ≥ 32 characters)
docker compose up --build
```

- **API**: `http://localhost:8080`
- **Health**: `GET http://localhost:8080/health`
- **Postgres from your machine** (psql, tests): host `localhost`, port **`5433`** (mapped from the container so it does not fight a local PostgreSQL on **5432**).

To run the API **on the host** (without the `api` container), install **Go 1.25+**, start Postgres (e.g. via Compose), set `DATABASE_URL` to use `localhost` instead of `postgres`, then:

```bash
cd backend
export DATABASE_URL='postgres://taskflow:taskflow@localhost:5433/taskflow?sslmode=disable'
export JWT_SECRET='dev-only-change-me-use-openssl-rand-hex-32-in-real-env'
go run ./cmd/server
```

## 4. Running migrations

Migrations apply **automatically** when the server starts (see `internal/db.RunMigrations`).

To run **manually** (e.g. from the `backend` directory with `migrate` CLI installed):

```bash
migrate -path ./migrations -database "$DATABASE_URL" up
migrate -path ./migrations -database "$DATABASE_URL" down 1
```

## 5. Test credentials

After migrations (including seed `000002_seed`):

```
Email:    test@example.com
Password: password123
```

## 6. API reference

Base URL: `http://localhost:8080`  
All JSON responses use `Content-Type: application/json`.

### Auth

| Method | Path | Body | Response |
|--------|------|------|----------|
| POST | `/auth/register` | `{ "name", "email", "password" }` | `201` `{ "token", "user": { "id", "name", "email" } }` |
| POST | `/auth/login` | `{ "email", "password" }` | `200` same shape as register |

### Projects (Bearer token required)

| Method | Path | Notes |
|--------|------|--------|
| GET | `/projects` | Optional `?page=&limit=` (defaults 1 / 20, max limit 100). Response includes `projects`, `page`, `limit`, `total`. |
| POST | `/projects` | `{ "name", "description?" }` → `201` project |
| GET | `/projects/:id` | Project plus `tasks` array |
| PATCH | `/projects/:id` | `{ "name?", "description?" }` — **owner only** |
| DELETE | `/projects/:id` | **Owner only** — `204` |
| GET | `/projects/:id/stats` | Bonus: `{ "counts_by_status", "counts_by_assignee" }` |

### Tasks (Bearer token required)

| Method | Path | Notes |
|--------|------|--------|
| GET | `/projects/:id/tasks` | Optional `?status=todo|in_progress|done`, `?assignee=<uuid>`, `?page=&limit=` |
| POST | `/projects/:id/tasks` | `{ "title", "description?", "priority?", "assignee_id?", "due_date?" }` — default status `todo` |
| PATCH | `/tasks/:id` | Partial update; use `"assignee_id": null` to unassign |
| DELETE | `/tasks/:id` | **Project owner** or **task creator** — `204` |

### Errors

- `400` `{ "error": "validation failed", "fields": { ... } }`
- `401` `{ "error": "unauthorized" }`
- `403` `{ "error": "forbidden" }`
- `404` `{ "error": "not found" }`

**Postman**: import `api/postman/TaskFlow.postman_collection.json`. Run **Auth Login** first (it saves `token` to a collection variable).

## 7. What you’d do with more time

- **Automated CI** running `go test`, `golangci-lint`, and integration tests against a Compose Postgres service.
- **OpenAPI** spec generated from code or hand-written and kept in sync with the Postman collection.
- **Refresh tokens**, **rate limiting** on `/auth/*`, and structured audit logs for security-relevant actions.
- **Row-level tests** for every authorization edge case (IDOR attempts, delete rules).
- **Idempotency keys** for task creation if used from unreliable clients.

---

### Integration tests (optional)

With Postgres reachable:

```bash
cd backend
export TEST_DATABASE_URL='postgres://taskflow:taskflow@localhost:5433/taskflow?sslmode=disable'
go test ./internal/integration/ -v
```

---

### Repo layout

- `backend/cmd/server` — entrypoint, HTTP server, graceful shutdown  
- `backend/internal/` — config, db, handlers, middleware, store, auth  
- `backend/migrations/` — SQL up/down migrations and seed  
- `backend/seeds/seed.sql` — copy of seed data for reference  
- `docker-compose.yml` — Postgres + API  
- `api/postman/` — Postman collection  
