import type { AnalysisJob, DocumentRecord, DocumentTemplate, TemplateRecord } from '../types';

const API = '/api/v1';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (!(init?.body instanceof FormData)) headers.set('Content-Type', 'application/json');
  const response = await fetch(`${API}${path}`, { ...init, headers });
  if (!response.ok) {
    let message = `Request failed (${response.status})`;
    try {
      const payload = await response.json() as { error?: string };
      if (payload.error) message = payload.error;
    } catch { /* response may not be JSON */ }
    throw new Error(message);
  }
  return response.json() as Promise<T>;
}

export async function listTemplates(): Promise<TemplateRecord[]> {
  const result = await request<{ items: TemplateRecord[] }>('/templates');
  return result.items;
}

export async function saveTemplate(id: string, template: DocumentTemplate, documentType = 'custom'): Promise<TemplateRecord> {
  return request<TemplateRecord>(`/templates/${id}`, {
    method: 'PUT',
    body: JSON.stringify({ documentType, template }),
  });
}

export async function uploadDocument(file: File): Promise<DocumentRecord> {
  const form = new FormData();
  form.append('file', file);
  return request<DocumentRecord>('/documents', { method: 'POST', body: form });
}

export async function exportTemplate(id: string, format: 'html' | 'pdf'): Promise<Blob> {
  const response = await fetch(`${API}/templates/${id}/export?format=${format}`);
  if (!response.ok) {
    let message = `Export failed (${response.status})`;
    try { const payload = await response.json() as { error?: string }; if (payload.error) message = payload.error; } catch { /* ignore */ }
    throw new Error(message);
  }
  return response.blob();
}


export async function startDocumentAnalysis(documentId: string): Promise<AnalysisJob> {
  return request<AnalysisJob>(`/documents/${documentId}/analyze`, { method: 'POST' });
}

export async function getAnalysisJob(jobId: string): Promise<AnalysisJob> {
  return request<AnalysisJob>(`/analysis-jobs/${jobId}`);
}
