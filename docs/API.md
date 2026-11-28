# API notes

Base path: `/api/v1`.

All JSON requests use `Content-Type: application/json`. Error responses use `{ "error": "message" }`.

## Templates

### Create

`POST /templates`

```json
{
  "clientId": null,
  "documentType": "invoice",
  "template": {
    "version": 1,
    "name": "Example invoice",
    "description": "A reusable invoice layout",
    "document": { "width": 210, "height": 297, "unit": "mm", "orientation": "portrait", "background": "#ffffff" },
    "components": []
  }
}
```

Returns `201` and the created record. `clientId` is optional and may be omitted.

### Update

`PUT /templates/{id}`

Uses the same request body. The current template is replaced and a new `template_versions` row is written in the same database transaction. Returns the updated record, including its incremented `version`.

### List and read

- `GET /templates` returns `{ "items": [...] }`.
- `GET /templates?client_id={clientId}` filters by client.
- `GET /templates/{id}` returns one template record.
- `GET /templates/{id}/versions` returns saved snapshots newest-first.

### Export

- `GET /templates/{id}/export?format=html` downloads standalone HTML.
- `GET /templates/{id}/export?format=pdf` downloads a PDF rendered by Chromium.

The default format is HTML. PDF export returns `501` with a setup message when Chromium cannot be found.

## Clients

### Create

`POST /clients`

```json
{
  "name": "Northwind Traders",
  "email": "accounts@example.com",
  "brandColor": "#2563eb",
  "logoUrl": ""
}
```

`name` is required. `brandColor` defaults to `#2563eb`.

### List

`GET /clients` returns `{ "items": [...] }`.

## Source documents

### Upload

`POST /documents` accepts multipart form data with a required `file` field and optional `client_id` field. Supported file formats are PDF, JPEG, PNG, and WEBP. Maximum file size is 20 MB.

### File access

`GET /documents/{id}/file` streams the stored source file.

### Start analysis

`POST /documents/{id}/analyze` starts asynchronous document analysis and returns `202 Accepted` with an analysis job. It requires `OPENAI_API_KEY` to be configured on the API server; otherwise it returns `503 Service Unavailable`.

The current pipeline:

1. For PDFs, renders page 1 to PNG using `pdftoppm` (Poppler); raster-image uploads are used directly.
2. Applies EXIF orientation, small-angle deskew, transparency flattening, metadata stripping, and image-size normalization when ImageMagick is installed.
3. Uses Tesseract TSV output as an optional text/bounding-box hint.
4. Sends the prepared image and OCR hints to the configured OpenAI Responses vision model with a strict JSON Schema response format.
5. Validates the returned template with the backend template model.
6. Creates a new saved template and marks the job succeeded.

Only page 1 is analyzed for PDF uploads in this version. A finding is included when a multi-page source is detected. The job worker runs in-process with a maximum of two concurrent jobs. Queued and interrupted jobs are requeued on API startup; use a durable external worker queue before horizontal scaling or production deployment.

### Read analysis job

`GET /analysis-jobs/{id}` returns the job status. Status values are `queued`, `running`, `succeeded`, or `failed`. On success, `result` contains `documentType`, `confidence`, `findings`, and the generated `template`; `templateId` identifies the saved template. The frontend polls this endpoint and loads the generated template into the editor automatically. The detected `documentType` is retained when the user saves or exports the edited template.

Example successful result:

```json
{
  "id": "job-id",
  "documentId": "document-id",
  "status": "succeeded",
  "provider": "openai-responses",
  "templateId": "template-id",
  "result": {
    "documentType": "invoice",
    "confidence": 0.91,
    "findings": [],
    "template": {
      "version": 1,
      "name": "Invoice",
      "document": { "width": 210, "height": 297, "unit": "mm", "orientation": "portrait", "background": "#ffffff" },
      "components": []
    }
  }
}
```

### Provider configuration

Set `OPENAI_API_KEY` on the backend. `AI_MODEL` defaults to `gpt-6-luna`; `AI_API_URL` defaults to the OpenAI Responses endpoint. `AI_TIMEOUT` defaults to `150s`. Do not put the API key in frontend environment variables or commit it to source control.

The provider uses Responses API image input and Structured Outputs. Source image bytes and the optional OCR transcript are sent to the configured provider. The request sets `store: false`; review the provider data terms and obtain appropriate authorization before processing sensitive documents. The generated JSON is still validated by the application; schema-constrained output does not replace business validation.
