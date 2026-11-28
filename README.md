# DocuForge AI

DocuForge AI is an MVP foundation for turning document scans into reusable, editable document templates. It includes a Go API, PostgreSQL persistence, a React visual editor, a versioned JSON template model, a deterministic HTML renderer, and HTML/PDF export.

> **AI status:** the OpenAI Responses vision adapter is now connected. Set `OPENAI_API_KEY` to enable asynchronous document analysis. The model extracts visible text and reconstructs layout into the validated template JSON schema. Tesseract is used as an optional OCR/bounding-box hint; the vision model can still analyze images when Tesseract is unavailable. No AI result is fabricated.

## Current MVP features

- A4 document canvas with selectable and draggable components.
- Add text, shapes, dividers, tables, checkboxes, and image placeholders.
- Edit component text, bindings, position, dimensions, font size, weight, alignment, and colors.
- Store templates as validated JSONB in PostgreSQL.
- Maintain asynchronous analysis jobs with persistent status, structured results, and generated-template linkage.
- Analyze uploaded images and the first page of PDFs using a vision model; use optional Tesseract OCR hints.
- Keep an immutable snapshot whenever a template is updated.
- Upload PDF, JPG, PNG, and WEBP source files (20 MB maximum).
- Export template HTML and PDF (PDF requires Chromium).
- Seed a sample invoice on first startup.

## Run locally

Requirements: Go 1.23+, Node.js 20+, npm, PostgreSQL 15+, and an OpenAI API key for AI analysis. For local PDF/image preprocessing, install Poppler (`pdftoppm`), ImageMagick, and optionally Tesseract.

1. Start PostgreSQL:

   ```bash
   docker compose up -d db
   ```

2. Configure the API:

   ```bash
   cp .env.example .env
   # Edit .env and set OPENAI_API_KEY to enable AI analysis.
   set -a && source .env && set +a
   ```

   Keep the API key on the backend only; never put it in frontend environment variables.

   The defaults work when PostgreSQL is exposed on `localhost:5432` with the credentials in `docker-compose.yml`. The Go process reads environment variables; it does not parse `.env` itself.

3. Start the API:

   ```bash
   go mod tidy
   go run ./cmd/server
   ```

   The API listens on `http://localhost:8080`. It applies SQL migrations and inserts a sample invoice when the database has no templates.

4. Start the frontend in another terminal:

   ```bash
   cd web
   npm install
   npm run dev
   ```

   Open `http://localhost:5173`.

## Run everything with Docker Compose

```bash
docker compose up --build
```

Open `http://localhost:5173`. The API is available at `http://localhost:8080`. The API container installs Chromium so PDF export is available in the composed environment.

To stop the stack:

```bash
docker compose down
```

To remove the local database and uploaded-file volumes too:

```bash
docker compose down -v
```

## API overview

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/health` | Health check |
| `GET` | `/api/v1/templates` | List templates; optional `?client_id=` filter |
| `POST` | `/api/v1/templates` | Create a template |
| `GET` | `/api/v1/templates/{id}` | Read a template |
| `PUT` | `/api/v1/templates/{id}` | Update a template and create a version snapshot |
| `GET` | `/api/v1/templates/{id}/versions` | List saved versions |
| `GET` | `/api/v1/templates/{id}/export?format=html` | Download standalone HTML |
| `GET` | `/api/v1/templates/{id}/export?format=pdf` | Download PDF using Chromium |
| `GET` | `/api/v1/clients` | List clients |
| `POST` | `/api/v1/clients` | Create a client |
| `GET` | `/api/v1/documents` | List uploaded source documents |
| `POST` | `/api/v1/documents` | Upload multipart field `file` |
| `GET` | `/api/v1/documents/{id}/file` | View/download source file |
| `POST` | `/api/v1/documents/{id}/analyze` | Start asynchronous AI document analysis (`202`) |
| `GET` | `/api/v1/analysis-jobs/{id}` | Read analysis job status and generated template |

`POST /api/v1/templates` and `PUT /api/v1/templates/{id}` accept:

```json
{
  "documentType": "invoice",
  "template": {
    "version": 1,
    "name": "Example invoice",
    "document": {
      "width": 210,
      "height": 297,
      "unit": "mm",
      "orientation": "portrait",
      "background": "#ffffff"
    },
    "components": []
  }
}
```

`clientId` is optional. See `docs/template-schema.json` for the canonical JSON Schema and `docs/API.md` for request and response notes.

## Template model

The template JSON is the source of truth. The app never executes AI-generated HTML or JavaScript. The API validates page dimensions, component IDs, component types, component bounds, and style values. The HTML renderer escapes component text and only renders the supported component types.

Supported component types in schema version 1:

- `text`
- `image`
- `rect`
- `line`
- `table`
- `checkbox`
- `page_number`

Coordinates and dimensions are expressed in millimeters. The first release renders a single page; multi-page flow, repeating data-bound rows, advanced typography, and font embedding are follow-on work.

## AI document analysis

The OpenAI Responses adapter is configured with environment variables:

```bash
OPENAI_API_KEY=your-server-side-api-key
AI_MODEL=gpt-6-luna
AI_API_URL=https://api.openai.com/v1/responses
AI_TIMEOUT=150s
```

The flow is asynchronous: upload a document, click **Analyze layout**, poll the returned job ID, then load the generated template into the existing editor. A successful job automatically creates a new saved template and an initial version snapshot.

PDF files are rendered to a page-one PNG using Poppler `pdftoppm`. Image processing then uses ImageMagick when available to apply EXIF orientation, deskew small rotations, flatten transparency, strip metadata, and resize to a maximum 1800px edge. Tesseract TSV OCR is optional and supplies a bounded transcript with approximate word boxes as an aid to the vision model. The AI provider itself is still responsible for visual structure recognition and text transcription.

Source images and OCR text are sent to the configured OpenAI API for analysis; do not process confidential documents unless you have authorization and have reviewed the provider terms that apply to your use. The API request sets `store: false`. The model receives an image plus a strict JSON Schema output definition. Application code then sanitizes IDs and dimensions and validates the generated layout with `model.Template.Validate()` before persistence. AI-generated HTML, CSS, JavaScript, and external image URLs are never executed or trusted.

**Current limitation:** only the first PDF page is converted and analyzed because template schema v1 is a single-page document model. The analysis result includes a review finding for multi-page PDFs. The worker is in-process with two concurrent jobs. Queued and interrupted jobs are requeued from PostgreSQL on API startup, but use a dedicated queue/worker service before running multiple API replicas.

See `docs/API.md` for the API contract and job response format.

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `HTTP_ADDR` | `:8080` | API bind address |
| `DATABASE_URL` | local PostgreSQL URL | PostgreSQL connection string |
| `UPLOAD_DIR` | `./uploads` | Local source-file storage directory |
| `WEB_ORIGIN` | `http://localhost:5173` | Allowed dev CORS origin |
| `BROWSER_BIN` | auto-detect | Chromium executable path for PDF export |
| `OPENAI_API_KEY` | empty | Enables AI analysis; server-side secret only |
| `AI_MODEL` | `gpt-6-luna` | Vision model for document analysis |
| `AI_API_URL` | OpenAI Responses endpoint | Responses API endpoint |
| `AI_TIMEOUT` | `150s` | Per-job AI request timeout |

## Tests and build

```bash
gofmt -w $(find cmd internal -name '*.go')
go test ./...
go build ./cmd/server

cd web
npm run build
```

## Known limitations

- Only the first PDF page is analyzed; multi-page template editing is not implemented.
- Analysis jobs run inside the API process; use a dedicated queue/worker service before horizontal scaling.
- The canvas currently edits a single A4 page; page sizes can be changed in document settings, but there is no multi-page editor.
- Dragging repositions components; resizing is currently done with the numeric width/height controls.
- Client records and `clientId` association exist in the API/database, but a full client-branding management workflow is not yet exposed in the UI.
- Data bindings are stored as metadata/placeholders; actual document-data evaluation and repeated row binding are not implemented yet.
- Browser PDF fidelity depends on Chromium and available fonts.
- Authentication, authorization, tenant isolation, audit history, and production object storage must be added before internet-facing deployment.
