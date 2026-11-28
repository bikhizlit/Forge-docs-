# Architecture

## Design principle

The template JSON is the canonical source of truth. AI analysis produces a constrained JSON document model, never executable HTML or JavaScript. The editor edits the same model that the renderer consumes.

## Main components

- **React editor:** page canvas, component/layer selection, inspector, upload, save, and export actions.
- **Go API:** request validation, template lifecycle, client/document records, upload handling, export orchestration.
- **PostgreSQL:** client, source document, template, and immutable template-version records.
- **Local file storage:** development source uploads. Replace with an S3-compatible object store before production.
- **HTML renderer:** maps the allowed component set to escaped HTML and print CSS.
- **Chromium PDF renderer:** prints the standalone HTML with zero page margins.
- **AI analysis adapter:** document preprocessing, optional Tesseract OCR, OpenAI Responses vision analysis, strict structured JSON output, and template validation. The provider is isolated from editor and persistence.

## Request flow

```mermaid
flowchart TD
    Browser[React editor] --> API[Go API]
    API --> DB[(PostgreSQL)]
    API --> Files[Source file storage]
    API --> Renderer[Template HTML renderer]
    Renderer --> HTML[HTML export]
    Renderer --> Chromium[Chromium]
    Chromium --> PDF[PDF export]
    Files --> Worker[Analysis worker]
    Worker --> Prep[Image / PDF preprocessing]
    Prep --> OCR[Optional Tesseract OCR]
    Prep --> Vision[OpenAI Responses vision model]
    OCR --> Vision
    Vision --> Model[Validated template JSON]
    Model --> DB
```

## Template update lifecycle

1. Decode request JSON with unknown fields rejected.
2. Validate schema version, dimensions, supported types, IDs, colors, and bounds.
3. Update the `templates` row and insert a `template_versions` snapshot in one transaction.
4. Render exports only from the stored, validated model.

## Security boundaries

- AI output will be treated as untrusted data and validated before persistence.
- Uploaded document images and optional OCR transcripts are sent to the configured AI provider; avoid sending sensitive documents without authorization and a review of applicable provider terms.
- Provider requests set `store: false`; that setting does not replace a review of provider data-handling policies.
- Component text is escaped by Go's `html/template` renderer.
- Arbitrary scripts, event handlers, style blocks, and unknown component types are not supported.
- Image sources are restricted to HTTP(S), local-root paths, or common base64 image data URLs.
- Authentication, tenant isolation, CSRF policy, quotas, and malware scanning are not part of this MVP and are required before production deployment.
