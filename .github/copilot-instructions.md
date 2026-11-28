# DocuForge AI repository guide

## Build, test, and run

- Backend dependencies and database:
  - `docker compose up -d db`
  - copy `.env.example` to `.env`, then export it (`set -a && source .env && set +a`) before starting Go; the Go process does not load `.env` automatically.
- Backend:
  - Run: `go run ./cmd/server`
  - Build: `go build ./cmd/server` or `make build`
  - Format: `make format`
- Backend tests:
  - Full suite: `go test ./...`
  - One package: `go test ./internal/model`
  - One test: `go test ./internal/model -run TestTemplateRejectsDuplicateComponentIDs`
- Frontend:
  - Install: `cd web && npm install`
  - Development: `cd web && npm run dev`
  - Build/type-check: `cd web && npm run build`
  - Preview: `cd web && npm run preview`
- Full Docker stack: `docker compose up --build`
- Stop: `docker compose down`; remove database/upload volumes with `docker compose down -v`

The API code defaults to `HTTP_ADDR=:8090`, PostgreSQL URL `DATABASE_URL` (required), `UPLOAD_DIR=./uploads`, and `WEB_ORIGIN=http://localhost:5173`. Vite proxies `/api` and `/health` to `localhost:8090`.

There is no frontend test or lint script in `web/package.json`.

The workspace Playwright MCP server is configured in `.mcp.json`. Use it for browser-level checks of the React editor, including canvas interactions, uploads, polling of analysis jobs, save/export behavior, and responsive layout.

## Architecture

- `cmd/server/main.go` is the composition root. It loads configuration, opens PostgreSQL, runs embedded migrations, seeds the sample invoice, creates the upload directory and AI provider, resumes interrupted jobs, and starts the HTTP server.
- `internal/httpapi` contains the HTTP handlers and middleware. Routes are registered in `server.go`; template, document, client, export, and analysis behavior is split across package files.
- `internal/model/template.go` is the canonical template schema and validation boundary. `internal/store` stores templates as JSONB and creates immutable `template_versions` snapshots in the same PostgreSQL transaction as template updates.
- `internal/store/migrations/*.sql` are embedded and applied on every API startup.
- `internal/render` converts the validated template model to standalone HTML and Chromium PDF. It escapes text and only supports the declared component types.
- `internal/analysis` owns document preprocessing, provider abstraction, and the asynchronous job pipeline. The HTTP API launches at most two in-process workers and persists job state in PostgreSQL.
- `web/src/App.tsx` is the visual editor and orchestration layer. `web/src/types.ts` mirrors the API template types, `web/src/lib/api.ts` owns HTTP calls, and `web/src/data/sampleInvoice.ts` supplies the default model.

The template JSON is shared end-to-end: the React editor edits it, `model.Template.Validate()` validates API and AI input, PostgreSQL stores it, and the renderer consumes it. New rendering or component work must update the model, validator, React editor, and renderer together.

## Repository conventions

- Coordinates, dimensions, page size, and page-position styles use millimeters. The supported template is a single-page, schema-v1 document.
- Supported component types are exactly `text`, `image`, `rect`, `line`, `table`, `checkbox`, and `page_number`. Component IDs must match `^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$` and be unique within a template.
- API JSON writes are strict: unknown JSON fields are rejected and request bodies are limited to 4 MB. Keep request structs and the frontend TypeScript types aligned.
- Validate every template through `model.Template.Validate()` before persistence or rendering. Do not add executable HTML, JavaScript, CSS blocks, arbitrary image sources, or unknown component types.
- Template text is escaped by the renderer. Image sources are limited by `safeImageSource`; preserve this allowlist when changing image handling.
- Template updates and successful AI analysis must persist a `template_versions` snapshot. Put template plus snapshot changes in one transaction.
- The API returns `{ "error": "message" }` for errors. List endpoints wrap records in `{ "items": [...] }`; API routes live under `/api/v1`.
- AI analysis is optional and provider configuration belongs only on the backend. Source images and OCR text may be sent to the provider, while generated output must be normalized and validated before use.
- The code currently defaults AI to `google/gemma-4-31b-it:free` at the OpenRouter Responses endpoint. Override `AI_MODEL`, `AI_API_URL`, and `AI_TIMEOUT` explicitly for a provider other than that default.
- PDF page-one analysis depends on Poppler `pdftoppm`; image normalization prefers ImageMagick `magick`/`convert`; Tesseract OCR and Chromium PDF export are optional/auto-detected system tools. The Docker image installs these tools.
