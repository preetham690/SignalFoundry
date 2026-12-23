# SignalFoundry

### Evidence-driven intelligence for discovering software opportunities.

SignalFoundry is a research intelligence platform that discovers overlooked software problems by analyzing real-world technical discussions across developer communities.

Instead of generating generic startup ideas, it collects actual evidence from GitHub, Hacker News, and Stack Exchange, identifies recurring pain points, correlates related discussions, and produces traceable software opportunity hypotheses with AI-assisted analysis.

## Core Features

- **Multi-source Research:** Collect technical discussions from GitHub, Hacker News, and Stack Exchange.
- **Problem Detection:** Identify developer complaints, feature requests, workflow inefficiencies, and missing capabilities.
- **Evidence Clustering:** Group related technical problems using similarity-based analysis.
- **Cross-source Correlation:** Investigate whether problems appear across independent developer communities.
- **LLM-assisted Analysis:** Generate structured opportunity hypotheses using configurable language-model providers.
- **Competitor Research:** Record evidence-backed competitor findings.
- **Evidence Traceability:** Link opportunity hypotheses to original discussions and source documents.
- **Research Dashboard:** Explore research scans, evidence, opportunity clusters, and validation progress.

## Architecture

```text
             SignalFoundry
                   |
          Next.js Frontend
                   |
              Go REST API
                   |
          Research Job Queue
                   |
          Source Collection
          /       |       \
       GitHub   HackerNews  StackExchange
          \       |       /
           Evidence Storage
                   |
          Problem Classification
                   |
          Similarity Clustering
                   |
          Cross-source Correlation
                   |
          LLM-assisted Analysis
                   |
          Opportunity Validation
                   |
          Research Dashboard
```

## Technology Stack

| Component | Technology |
|---|---|
| Frontend | Next.js 16, React 19 |
| Language | TypeScript |
| Styling | Tailwind CSS |
| Backend | Go |
| Database | SQLite |
| APIs | GitHub REST API |
| External Sources | Hacker News Algolia API, Stack Exchange API |
| AI Integration | Configurable LLM provider |
| Job Processing | Background research pipeline |

## Project Structure

```text
SignalFoundry/
├── backend/
│   ├── cmd/
│   └── internal/
│       ├── api/
│       ├── database/
│       ├── github/
│       ├── jobs/
│       ├── llm/
│       ├── models/
│       ├── research/
│       └── source/
└── frontend/
    ├── public/
    └── src/
        ├── app/
        ├── components/
        └── lib/
```

## Local Development

Everything runs locally: the Go backend serves the REST API on `http://localhost:8080` and the Next.js frontend on `http://localhost:3000`. The frontend calls the backend directly; the backend's CORS allow-list defaults to `http://localhost:3000`, so the default ports need no extra configuration.

### Prerequisites

| Requirement | Version | Notes |
|---|---|---|
| Go | 1.26.x or later | `backend/go.mod` declares `go 1.26.1` |
| Node.js | 20.9.0 or later | Engine requirement of the installed Next.js 16.5.1 |
| npm | ships with Node | the project locks dependencies with `package-lock.json` |

- **No database server is required.** SQLite is embedded through the pure-Go driver `modernc.org/sqlite`, so there is no C toolchain or SQLite install to set up.
- **No external service is required to boot the app.** The Hacker News and Stack Exchange adapters use public APIs, and research scans run without any credentials (see [API Credentials and Optional Integrations](#api-credentials-and-optional-integrations)).
- Internet access is needed for GitHub scans and external source research.

### 1. Install frontend dependencies

```bash
cd frontend
npm install
```

This installs Next.js 16.5.1, React 19.3.1, Tailwind CSS 4.3.3, TypeScript 5.x, and ESLint 10 as pinned by `package.json` / `package-lock.json`.

### 2. Configure frontend environment variables

Create the local env file from the committed example:

```bash
cd frontend
cp .env.example .env.local
```

The only frontend environment variable read in the source code is:

| Variable | Default (in-code fallback) | Purpose |
|---|---|---|
| `NEXT_PUBLIC_API_BASE_URL` | `http://localhost:8080/api/v1` | Base URL the dashboard uses to call the Go backend |

- `.env.local` is git-ignored (`.env*` except `.env.example`); never commit secrets.
- `NEXT_PUBLIC_*` values are inlined at build time: after changing one, restart `npm run dev`, or re-run `npm run build` for a production build.
- If you run both apps with default settings, this variable can be left as-is (or omitted entirely).

### 3. Configure backend environment variables

The backend reads environment variables from the process environment at startup (`backend/internal/config/config.go`). **It does not load a `.env` file** — export the variables in your shell (or use a shell profile / tool such as `direnv`).

| Variable | Default | Required? |
|---|---|---|
| `APP_ENV` | `development` | No |
| `BACKEND_PORT` | `8080` | No |
| `FRONTEND_URL` | `http://localhost:3000` | No — drives the CORS allow-list |
| `DATABASE_PATH` | `./data/signalfoundry.db` | No — resolved relative to the directory you start the server from |
| `GITHUB_TOKEN` | _(empty)_ | No — without it, GitHub access is unauthenticated with the lower public rate limits |
| `GITHUB_API_BASE` | `https://api.github.com` | No — override for API mirrors |
| `LLM_PROVIDER` | `openai-compatible` | No |
| `LLM_BASE_URL` | `http://127.0.0.1:31415/v1` | No — needed for LLM-assisted analysis |
| `LLM_API_KEY` | _(empty)_ | No — needed for LLM-assisted analysis |
| `LLM_MODEL` | _(empty)_ | No — recommended; the gateway may pick a default model |
| `LLM_TIMEOUT_SECONDS` | `120` | No |

Example (placeholders only — never commit real values):

```bash
export GITHUB_TOKEN="<your_github_token>"
export LLM_BASE_URL="<your_llm_gateway_base_url>/v1"
export LLM_API_KEY="<your_llm_api_key>"
export LLM_MODEL="<your_model_name>"
# optional overrides: BACKEND_PORT, DATABASE_PATH, FRONTEND_URL, LLM_TIMEOUT_SECONDS
```

### 4. Start the Go backend

```bash
cd backend
go run ./cmd/server
```

- It listens on `:8080` (`BACKEND_PORT`) and logs to stderr, e.g. `backend listening addr=:8080 env=development github_authenticated=false llm_configured=false`.
- Check it: `curl http://localhost:8080/api/v1/health` → `{"status":"ok","database":"ok",...}`.
- The API is rooted at `/api/v1` (research, evidence, opportunities, external sources, settings, health).
- SIGINT/SIGTERM trigger a graceful shutdown; jobs that were running at shutdown are marked failed and can be retried (see [Database and Migrations](#database-initialization-and-migrations)).
- Alternatively, build a binary: `go build -o signalfoundry-server ./cmd/server && ./signalfoundry-server` (a `-version` flag prints the build banner).

### 5. Start the Next.js frontend

Development:

```bash
cd frontend
npm run dev
# open http://localhost:3000
```

Production:

```bash
cd frontend
npm run build
npm start
```

## API Credentials and Optional Integrations

**Required credentials: none.** The full pipeline boots and runs with zero credentials; each integration below is optional.

| Integration | Credentials | Effect when not configured |
|---|---|---|
| GitHub (issue scans) | `GITHUB_TOKEN` (personal access token), `GITHUB_API_BASE` | Unauthenticated access with the lower public rate limits; scans still work |
| LLM analysis | `LLM_BASE_URL` + `LLM_API_KEY` (+ `LLM_MODEL`), OpenAI-compatible protocol | LLM stage is skipped; opportunity generation falls back to the deterministic pipeline |
| Hacker News | none (public Algolia API) | enabled; unauthenticated rate limit is 4 requests/second |
| Stack Exchange | none (public API) | enabled; without a key the public limit is 300 requests/day |
| Reddit | none currently wired | disabled stub; `GET /api/v1/sources` reports `disabled` with instructions |

Notes:

- **GitHub token**: raise rate limits for issue scans; an invalid/expired token makes scans fail with `github authentication failed` (401/403).
- **LLM**: verify connectivity from the Settings page or with `POST /api/v1/settings/llm/test`.
- **Stack Exchange**: the Go client supports an optional API key parameter to raise the daily quota, but the server registers the adapter without a key today (no env var wires one in).
- **Reddit**: the source code documents that enabling the adapter requires `REDDIT_CLIENT_ID` and `REDDIT_CLIENT_SECRET` (OAuth app at `https://www.reddit.com/prefs/apps`), and `GET /api/v1/sources` surfaces that hint — the server currently registers the adapter without credentials, so it reports no data.
- `GET /api/v1/sources` shows live configuration status for every provider.
- Never commit real tokens. `.env*` files are git-ignored in the frontend (except `.env.example`), and the backend takes values from the process environment.

## Database Initialization and Migrations

- **No manual setup.** On startup, the backend creates the parent directory and SQLite file at `DATABASE_PATH` (default `./data/signalfoundry.db` relative to the start directory — so running `go run ./cmd/server` from `backend/` creates `backend/data/signalfoundry.db`), and enables WAL mode, `foreign_keys=ON`, and `busy_timeout=5000`.
- **Migrations are embedded and automatic.** The SQL files `backend/internal/database/migrations/001_initial.sql`, `002_external_sources.sql`, and `003_competitor_facts_enhancements.sql` are compiled into the binary and applied in version order at startup; already-applied versions are tracked in the `migrations` table and skipped. Each migration runs in a transaction, and a failure aborts the boot with a `migration N (name): ...` error.
- `backend/data/` and `*.db*` files are git-ignored: a fresh checkout has no database, and the first backend run creates it.
- **Job persistence.** Research jobs are stored in the database, so in-flight research survives a restart. On boot, jobs that were `running` are marked failed with `SERVER_RESTART_INTERRUPTED` (retryable); a retry resumes from the last checkpoint and preserves already-collected data.
- Run **one** backend instance per database file.

## Running Tests and Checks

Backend (from `backend/`):

```bash
go build ./...        # compile check
go vet ./...          # static analysis
go test ./...         # unit tests (github, jobs, research packages)
go test -race ./...   # tests under the race detector
```

Frontend (from `frontend/`):

```bash
npm run lint          # ESLint (eslint-config-next: core-web-vitals + typescript)
npm run build         # production build; also type-checks the TypeScript code
npx tsc --noEmit      # optional standalone type check (tsconfig already sets noEmit)
```

No frontend test runner is configured. All commands above were verified passing in this repository.

## Common Setup Errors and Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `listen tcp :8080: bind: address already in use` | Port 8080 is taken. Stop the other process, or start the backend with `BACKEND_PORT=<port>` and point `NEXT_PUBLIC_API_BASE_URL` at the new URL. |
| Frontend: "Unable to reach the SignalFoundry backend" / timeout | Backend not running, wrong `NEXT_PUBLIC_API_BASE_URL`, or port mismatch. Verify with `curl http://localhost:8080/api/v1/health`. Remember `NEXT_PUBLIC_*` values are inlined at build time — restart the dev server or rebuild after changing them. |
| CORS errors in the browser console | The backend only allows the `FRONTEND_URL` origin (default `http://localhost:3000`; empty/`null` Origin for non-browser clients). Serve the frontend from a different port/origin? Set `FRONTEND_URL` and restart the backend. |
| `github authentication failed` | `GITHUB_TOKEN` is set but invalid or expired. Unset it (unauthenticated works) or provide a valid token. |
| GitHub 403/429 / "rate limit exhausted" | Unauthenticated (or search) limit hit. The client waits for the limit reset (up to 15 minutes) and retries once; set `GITHUB_TOKEN` to raise the limits. |
| LLM stage skipped; "llm provider not configured (need base_url and model)" | Set `LLM_BASE_URL` and `LLM_API_KEY` (plus `LLM_MODEL` if the gateway requires it), restart the backend, then verify with the Settings LLM test / `POST /api/v1/settings/llm/test`. |
| Scan marked `SERVER_RESTART_INTERRUPTED` | The backend restarted (or was stopped) while the job ran. Collected data is preserved — retry the scan from the UI to resume from the last checkpoint. |
| SQLite busy/lock errors | Two backend instances sharing one `DATABASE_PATH`. Run one instance per database file (the driver sets `busy_timeout=5000` and serializes writes via WAL). |
| Backend exits with a `migration ...` error | An embedded migration failed. A fresh `DATABASE_PATH` is always migrated from scratch on first run, so re-pointing `DATABASE_PATH` to a new path is the clean reset. |
| `module requires go >= 1.26.1` | Install Go 1.26 or later. |
| Node engine error from Next.js | Node.js 20.9.0 or later is required. |
| `no such file or directory` for the database | `DATABASE_PATH` is relative — start the server from `backend/`, or use an absolute path. |

## Research Integrity

SignalFoundry is designed around evidence traceability and transparent analysis.

- Original source material is preserved.
- AI-generated hypotheses are distinguished from observed facts.
- Similarity matches are not automatically treated as independent corroboration.
- Technical opportunity signals are kept separate from market validation.
- Developer discussions alone do not establish willingness to pay or product-market fit.

## Project Status

Active development. The platform currently implements GitHub research, external source adapters, evidence extraction, problem clustering, cross-source correlation, opportunity generation, and validation workflows.

## License

License to be determined.