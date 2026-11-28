import { useEffect, useMemo, useRef, useState } from 'react';
import type { CSSProperties, PointerEvent } from 'react';
import {
  AlignLeft, ArrowDownToLine, Check, CircleHelp, FileImage, FilePlus2,
  FileText, Layers, LoaderCircle, Maximize2, Moon, Minus, MoreHorizontal,
  Redo2, ScanText, Save, Settings2, Sparkles, Square, Sun, Table2, Trash2,
  Type, Undo2, Upload, X, ZoomIn, ZoomOut,
} from 'lucide-react';
import { exportTemplate, getAnalysisJob, listTemplates, saveTemplate, startDocumentAnalysis, uploadDocument } from './lib/api';
import { sampleInvoice } from './data/sampleInvoice';
import type { AnalysisJob, ComponentStyle, DocumentComponent, DocumentRecord, DocumentTemplate, TemplateRecord } from './types';
import './styles.css';

const FALLBACK_ID = '10000000-0000-4000-8000-000000000001';

type DragState = { id: string; pointerId: number; startX: number; startY: number; originX: number; originY: number };
type DocumentPalette = {
  id: string;
  name: string;
  page: string;
  primary: string;
  accent: string;
  text: string;
  muted: string;
  border: string;
  surface: string;
};

const DOCUMENT_PALETTES: DocumentPalette[] = [
  { id: 'classic', name: 'Classic blue', page: '#ffffff', primary: '#172554', accent: '#2563eb', text: '#334155', muted: '#64748b', border: '#cbd5e1', surface: '#f8fafc' },
  { id: 'ocean', name: 'Ocean', page: '#f8fcff', primary: '#123047', accent: '#0785a1', text: '#29475a', muted: '#668293', border: '#c5dce5', surface: '#eaf5f8' },
  { id: 'forest', name: 'Forest', page: '#fbfdf9', primary: '#203b2c', accent: '#347c54', text: '#3e5547', muted: '#718476', border: '#d1dfd3', surface: '#eef5ee' },
  { id: 'terracotta', name: 'Terracotta', page: '#fffdfb', primary: '#4b2d26', accent: '#c45d3c', text: '#57443d', muted: '#8a746b', border: '#e5d2c9', surface: '#faf0e9' },
  { id: 'monochrome', name: 'Monochrome', page: '#ffffff', primary: '#171717', accent: '#404040', text: '#404040', muted: '#737373', border: '#d4d4d4', surface: '#f5f5f5' },
];

function cloneTemplate(source: DocumentTemplate): DocumentTemplate {
  return JSON.parse(JSON.stringify(source)) as DocumentTemplate;
}

function applyDocumentPalette(template: DocumentTemplate, palette: DocumentPalette): DocumentTemplate {
  return {
    ...template,
    document: { ...template.document, background: palette.page },
    components: template.components.map((component) => {
      const style = { ...component.style };
      switch (component.type) {
        case 'text': {
          const weight = Number.parseInt(style.fontWeight ?? '', 10);
          const isHeading = (Number.isFinite(weight) && weight >= 600) || style.fontWeight === 'bold' || (style.fontSize ?? 0) >= 16;
          style.color = isHeading ? palette.primary : (style.fontSize ?? 0) <= 8 ? palette.muted : palette.text;
          break;
        }
        case 'line':
          style.borderColor = palette.border;
          break;
        case 'rect':
          style.background = palette.surface;
          style.borderColor = palette.border;
          break;
        case 'table':
          style.color = palette.text;
          style.background = palette.surface;
          style.borderColor = palette.border;
          break;
        case 'checkbox':
          style.color = palette.text;
          style.borderColor = palette.accent;
          break;
        case 'page_number':
          style.color = palette.muted;
          break;
      }
      return { ...component, style };
    }),
  };
}

function darkPreviewStyle(component: DocumentComponent): ComponentStyle {
  const style = { ...component.style };
  switch (component.type) {
    case 'text': {
      const weight = Number.parseInt(style.fontWeight ?? '', 10);
      const isHeading = (Number.isFinite(weight) && weight >= 600) || style.fontWeight === 'bold' || (style.fontSize ?? 0) >= 16;
      style.color = isHeading ? '#f5f6fb' : (style.fontSize ?? 0) <= 8 ? '#aab2c2' : '#d8dce6';
      break;
    }
    case 'line':
      style.borderColor = '#50596b';
      break;
    case 'rect':
      style.background = '#222837';
      style.borderColor = '#50596b';
      break;
    case 'table':
      style.color = '#d8dce6';
      style.background = '#222837';
      style.borderColor = '#50596b';
      break;
    case 'checkbox':
      style.color = '#d8dce6';
      style.borderColor = '#aab2c2';
      break;
    case 'image':
      style.background = '#222837';
      style.borderColor = '#50596b';
      break;
    case 'page_number':
      style.color = '#aab2c2';
      break;
  }
  return style;
}

function formatLabel(value: string) {
  return value.replaceAll('_', ' ').replaceAll('-', ' ').replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function App() {
  const [template, setTemplate] = useState<DocumentTemplate>(() => cloneTemplate(sampleInvoice));
  const [appTheme, setAppTheme] = useState<'light' | 'dark'>(() => localStorage.getItem('docuforge-app-theme') === 'dark' ? 'dark' : 'light');
  const [selectedPalette, setSelectedPalette] = useState('');
  const [templateId, setTemplateId] = useState(FALLBACK_ID);
  const [templates, setTemplates] = useState<TemplateRecord[]>([]);
  const [documentType, setDocumentType] = useState('invoice');
  const [selectedId, setSelectedId] = useState<string | null>('company-name');
  const [zoom, setZoom] = useState(100);
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [connected, setConnected] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [autoSave, setAutoSave] = useState(() => localStorage.getItem('docuforge-autosave') === 'true');
  const [autoSavePaused, setAutoSavePaused] = useState(false);
  const [savedTemplateJSON, setSavedTemplateJSON] = useState(() => JSON.stringify(sampleInvoice));
  const [history, setHistory] = useState<{ past: DocumentTemplate[]; future: DocumentTemplate[] }>({ past: [], future: [] });
  const [exporting, setExporting] = useState<'html' | 'pdf' | null>(null);
  const [notice, setNotice] = useState<{ kind: 'success' | 'error' | 'info'; text: string } | null>(null);
  const [uploaded, setUploaded] = useState<DocumentRecord | null>(null);
  const [analysisJob, setAnalysisJob] = useState<AnalysisJob | null>(null);
  const [uploading, setUploading] = useState(false);
  const [startingAnalysis, setStartingAnalysis] = useState(false);
  const canvasRef = useRef<HTMLDivElement>(null);
  const uploadRef = useRef<HTMLInputElement>(null);
  const dragRef = useRef<DragState | null>(null);
  const dragHistoryRecordedRef = useRef(false);
  const templateRef = useRef(template);
  const hasUnsavedChanges = JSON.stringify(template) !== savedTemplateJSON;

  useEffect(() => {
    document.documentElement.dataset.appTheme = appTheme;
    localStorage.setItem('docuforge-app-theme', appTheme);
  }, [appTheme]);

  useEffect(() => {
    localStorage.setItem('docuforge-autosave', String(autoSave));
  }, [autoSave]);

  useEffect(() => {
    let active = true;
    listTemplates()
      .then((items) => {
        if (!active) return;
        setTemplates(items);
        if (items.length) {
          const first = items[0];
          setTemplateId(first.id);
          setDocumentType(first.documentType || 'custom');
          replaceTemplate(first.template);
          setSelectedId(first.template.components[0]?.id ?? null);
        }
        setConnected(true);
      })
      .catch(() => {
        if (active) setConnected(false);
      })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (!analysisJob?.id) return;
    if (analysisJob.status === 'succeeded' && analysisJob.result?.template) {
      replaceTemplate(analysisJob.result.template);
      setTemplateId(analysisJob.templateId ?? FALLBACK_ID);
      setDocumentType(analysisJob.result.documentType || 'other');
      setSelectedId(analysisJob.result.template.components[0]?.id ?? null);
      void listTemplates().then(setTemplates).catch((error: unknown) => {
        setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Could not refresh the template library.' });
      });
      setNotice({ kind: 'success', text: `AI generated a ${formatLabel(analysisJob.result.documentType)} template (${Math.round(analysisJob.result.confidence * 100)}% confidence). Review and correct it before use.` });
      return;
    }
    if (analysisJob.status === 'failed') {
      setNotice({ kind: 'error', text: analysisJob.errorMessage || 'Document analysis failed.' });
      return;
    }
    let cancelled = false;
    let timer: number | undefined;
    const poll = async () => {
      try {
        const current = await getAnalysisJob(analysisJob.id);
        if (cancelled) return;
        setAnalysisJob(current);
        if (current.status === 'succeeded' && current.result?.template) {
          replaceTemplate(current.result.template);
          setTemplateId(current.templateId ?? FALLBACK_ID);
          setDocumentType(current.result.documentType || 'other');
          setSelectedId(current.result.template.components[0]?.id ?? null);
          void listTemplates().then(setTemplates).catch((error: unknown) => {
            setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Could not refresh the template library.' });
          });
          setNotice({
            kind: 'success',
            text: `AI generated a ${formatLabel(current.result.documentType)} template (${Math.round(current.result.confidence * 100)}% confidence). Review and correct it before use.`,
          });
        } else if (current.status === 'failed') {
          setNotice({ kind: 'error', text: current.errorMessage || 'Document analysis failed.' });
        } else {
          timer = window.setTimeout(poll, 1600);
        }
      } catch (error) {
        if (!cancelled) {
          setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Could not check analysis progress.' });
          timer = window.setTimeout(poll, 3000);
        }
      }
    };
    void poll();
    return () => {
      cancelled = true;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [analysisJob?.id]);

  const selected = useMemo(
    () => template.components.find((component) => component.id === selectedId) ?? null,
    [template.components, selectedId],
  );

  function recordHistory(snapshot: DocumentTemplate) {
    setHistory((current) => ({
      past: [...current.past.slice(-79), cloneTemplate(snapshot)],
      future: [],
    }));
  }

  function replaceTemplate(next: DocumentTemplate) {
    const replacement = cloneTemplate(next);
    templateRef.current = replacement;
    setTemplate(replacement);
    setSavedTemplateJSON(JSON.stringify(replacement));
    setAutoSavePaused(false);
    setHistory({ past: [], future: [] });
  }

  function updateTemplate(mutator: (current: DocumentTemplate) => DocumentTemplate) {
    const current = templateRef.current;
    const next = mutator(current);
    if (next === current) return;
    if (!dragRef.current) recordHistory(current);
    templateRef.current = next;
    setTemplate(next);
    setAutoSavePaused(false);
  }

  function undo() {
    const previous = history.past.at(-1);
    if (!previous) return;
    const current = templateRef.current;
    const restored = cloneTemplate(previous);
    templateRef.current = restored;
    setTemplate(restored);
    setAutoSavePaused(false);
    setHistory({
      past: history.past.slice(0, -1),
      future: [...history.future.slice(-79), cloneTemplate(current)],
    });
  }

  function redo() {
    const next = history.future.at(-1);
    if (!next) return;
    const current = templateRef.current;
    const restored = cloneTemplate(next);
    templateRef.current = restored;
    setTemplate(restored);
    setAutoSavePaused(false);
    setHistory({
      past: [...history.past.slice(-79), cloneTemplate(current)],
      future: history.future.slice(0, -1),
    });
  }

  function selectTemplate(id: string) {
    if (id === templateId) return;
    const record = templates.find((item) => item.id === id);
    if (!record) return;
    if (hasUnsavedChanges && !window.confirm('You have unsaved changes. Switch templates and discard them?')) return;
    setTemplateId(record.id);
    setDocumentType(record.documentType || 'custom');
    replaceTemplate(record.template);
    setSelectedId(record.template.components[0]?.id ?? null);
    setSelectedPalette('');
    setInspectorOpen(false);
    setNotice(null);
  }

  function upsertTemplateRecord(record: TemplateRecord) {
    setTemplates((current) => [record, ...current.filter((item) => item.id !== record.id)]);
  }

  function updateComponent(id: string, patch: Partial<DocumentComponent>) {
    updateTemplate((current) => ({
      ...current,
      components: current.components.map((component) => component.id === id ? { ...component, ...patch } : component),
    }));
  }

  function updateStyle(id: string, patch: Partial<ComponentStyle>) {
    updateTemplate((current) => ({
      ...current,
      components: current.components.map((component) => component.id === id
        ? { ...component, style: { ...component.style, ...patch } }
        : component),
    }));
  }

  function addComponent(type: DocumentComponent['type']) {
    const id = `${type}-${crypto.randomUUID().slice(0, 8)}`;
    const component: DocumentComponent = {
      id,
      type,
      name: `${formatLabel(type)} ${template.components.length + 1}`,
      x: 24,
      y: 250,
      width: type === 'line' ? 80 : type === 'table' ? 160 : 60,
      height: type === 'line' ? 0 : type === 'table' ? 30 : 12,
      text: type === 'text' ? 'New text' : type === 'checkbox' ? 'Check this item' : undefined,
      columns: type === 'table' ? ['Description', 'Quantity', 'Amount'] : undefined,
      rows: type === 'table' ? [['Item one', '1', '0.00'], ['Item two', '1', '0.00']] : undefined,
      style: {
        fontSize: 10,
        color: '#334155',
        borderColor: type === 'line' || type === 'rect' ? '#cbd5e1' : undefined,
        borderWidth: type === 'line' ? 0.35 : type === 'rect' ? 0.3 : undefined,
        background: type === 'rect' ? '#f8fafc' : undefined,
      },
    };
    updateTemplate((current) => ({ ...current, components: [...current.components, component] }));
    setSelectedId(id);
  }

  function removeSelected() {
    if (!selectedId) return;
    updateTemplate((current) => ({ ...current, components: current.components.filter((item) => item.id !== selectedId) }));
    setSelectedId(null);
  }

  function startDrag(event: PointerEvent<HTMLDivElement>, component: DocumentComponent) {
    event.stopPropagation();
    if (!canvasRef.current) return;
    setSelectedId(component.id);
    setInspectorOpen(true);
    dragHistoryRecordedRef.current = false;
    dragRef.current = {
      id: component.id,
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      originX: component.x,
      originY: component.y,
    };
    event.currentTarget.setPointerCapture(event.pointerId);
  }

  function moveDrag(event: PointerEvent<HTMLDivElement>) {
    const drag = dragRef.current;
    const canvas = canvasRef.current;
    if (!drag || !canvas || drag.pointerId !== event.pointerId) return;
    if (!dragHistoryRecordedRef.current) {
      recordHistory(templateRef.current);
      dragHistoryRecordedRef.current = true;
    }
    const currentTemplate = templateRef.current;
    const bounds = canvas.getBoundingClientRect();
    const dx = ((event.clientX - drag.startX) / bounds.width) * currentTemplate.document.width;
    const dy = ((event.clientY - drag.startY) / bounds.height) * currentTemplate.document.height;
    const component = currentTemplate.components.find((item) => item.id === drag.id);
    if (!component) return;
    updateComponent(drag.id, {
      x: Math.max(0, Math.min(currentTemplate.document.width - component.width, Math.round((drag.originX + dx) * 10) / 10)),
      y: Math.max(0, Math.min(currentTemplate.document.height - component.height, Math.round((drag.originY + dy) * 10) / 10)),
    });
  }

  function endDrag(event: PointerEvent<HTMLDivElement>) {
    if (dragRef.current?.pointerId === event.pointerId) {
      dragRef.current = null;
      dragHistoryRecordedRef.current = false;
    }
  }

  async function handleSave(quiet = false) {
    const snapshot = cloneTemplate(templateRef.current);
    const snapshotJSON = JSON.stringify(snapshot);
    setSaving(true);
    setAutoSavePaused(false);
    if (!quiet) setNotice(null);
    try {
      const record = await saveTemplate(templateId, snapshot, documentType);
      setTemplateId(record.id);
      setDocumentType(record.documentType || documentType);
      setSavedTemplateJSON(snapshotJSON);
      upsertTemplateRecord(record);
      setConnected(true);
      if (!quiet) setNotice({ kind: 'success', text: `Saved version ${record.version}.` });
    } catch (error) {
      setAutoSavePaused(true);
      setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Could not save template.' });
    } finally { setSaving(false); }
  }

  async function handleExport(format: 'html' | 'pdf') {
    const snapshot = cloneTemplate(templateRef.current);
    const snapshotJSON = JSON.stringify(snapshot);
    let templateSaved = false;
    setExporting(format);
    setSaving(true);
    setAutoSavePaused(false);
    setNotice(null);
    try {
      const saved = await saveTemplate(templateId, snapshot, documentType);
      templateSaved = true;
      setTemplateId(saved.id);
      setDocumentType(saved.documentType || documentType);
      setSavedTemplateJSON(snapshotJSON);
      upsertTemplateRecord(saved);
      setConnected(true);
      const blob = await exportTemplate(saved.id, format);
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = `${snapshot.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.${format}`;
      anchor.click();
      URL.revokeObjectURL(url);
      setNotice({ kind: 'success', text: `${format.toUpperCase()} export is ready.` });
    } catch (error) {
      if (!templateSaved) setAutoSavePaused(true);
      setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Export failed.' });
    } finally {
      setSaving(false);
      setExporting(null);
    }
  }

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (!(event.metaKey || event.ctrlKey)) return;
      const key = event.key.toLowerCase();
      const target = event.target;
      const editingText = target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || (target instanceof HTMLElement && target.isContentEditable);
      if (key === 'z' && !editingText) {
        event.preventDefault();
        if (event.shiftKey) redo();
        else undo();
      } else if (key === 'y' && !editingText) {
        event.preventDefault();
        redo();
      } else if (key === 's') {
        event.preventDefault();
        if (hasUnsavedChanges && !saving && !loading) void handleSave();
      }
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [history, hasUnsavedChanges, saving, loading, templateId, documentType]);

  useEffect(() => {
    if (!autoSave || !connected || !hasUnsavedChanges || autoSavePaused || saving || loading) return;
    const timer = window.setTimeout(() => { void handleSave(true); }, 900);
    return () => window.clearTimeout(timer);
  }, [autoSave, connected, hasUnsavedChanges, autoSavePaused, saving, loading, template, templateId, documentType]);

  async function handleUpload(file?: File) {
    if (!file) return;
    setUploading(true);
    setNotice(null);
    setAnalysisJob(null);
    try {
      const result = await uploadDocument(file);
      setUploaded(result);
      setNotice({ kind: 'success', text: 'Document uploaded. Start AI analysis to generate an editable layout.' });
    } catch (error) {
      setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Upload failed.' });
    } finally {
      setUploading(false);
      if (uploadRef.current) uploadRef.current.value = '';
    }
  }

  async function handleAnalyze() {
    if (!uploaded) return;
    setStartingAnalysis(true);
    setNotice(null);
    setAnalysisJob(null);
    try {
      const job = await startDocumentAnalysis(uploaded.id);
      setAnalysisJob(job);
      setNotice({ kind: 'info', text: 'Document analysis queued. Keep this page open while the layout is being generated.' });
    } catch (error) {
      setNotice({ kind: 'error', text: error instanceof Error ? error.message : 'Could not start document analysis.' });
    } finally {
      setStartingAnalysis(false);
    }
  }

  function componentStyle(component: DocumentComponent): CSSProperties {
    return {
      left: `${(component.x / template.document.width) * 100}%`,
      top: `${(component.y / template.document.height) * 100}%`,
      width: `${(component.width / template.document.width) * 100}%`,
      height: component.type === 'line' ? 0 : `${(component.height / template.document.height) * 100}%`,
    };
  }

  function visualStyle(component: DocumentComponent): CSSProperties {
    const style = appTheme === 'dark' ? darkPreviewStyle(component) : component.style ?? {};
    return {
      width: '100%', height: '100%', color: style.color, background: style.background,
      fontSize: style.fontSize ? `${style.fontSize * 0.168}cqw` : undefined,
      fontFamily: style.fontFamily, fontWeight: style.fontWeight, textAlign: style.textAlign,
      borderColor: style.borderColor,
      borderWidth: style.borderWidth ? `${style.borderWidth / template.document.width * 100}cqw` : undefined,
      borderStyle: component.type === 'rect' ? 'solid' : undefined,
      padding: style.padding ? `${style.padding / template.document.width * 100}cqw` : undefined,
      borderRadius: style.borderRadius ? `${style.borderRadius / template.document.width * 100}cqw` : undefined,
      lineHeight: style.lineHeight,
    };
  }

  function renderComponent(component: DocumentComponent) {
    const style = visualStyle(component);
    if (component.type === 'rect') return <div className="document-rect" style={style} />;
    if (component.type === 'line') return <div className="document-line" style={{ width: '100%', borderTop: `${(component.style?.borderWidth ?? 0.3) / template.document.width * 100}cqw solid ${component.style?.borderColor ?? '#94a3b8'}` }} />;
    if (component.type === 'image') return <div className="document-image" style={style}>{component.src ? <img src={component.src} alt={component.name ?? ''} /> : <FileImage size={22} />}</div>;
    if (component.type === 'table') {
      return <div className="document-table" style={style}><table><thead><tr>{(component.columns ?? []).map((col, index) => <th key={`${col}-${index}`}>{col}</th>)}</tr></thead><tbody>{(component.rows ?? []).map((row, index) => <tr key={`${component.id}-row-${index}`}>{row.map((cell, cellIndex) => <td key={`${index}-${cellIndex}`}>{cell}</td>)}</tr>)}</tbody></table></div>;
    }
    if (component.type === 'checkbox') return <div className="document-checkbox" style={style}><span className={`checkbox-square ${component.checked ? 'checked' : ''}`}>{component.checked ? '✓' : ''}</span>{component.text}</div>;
    if (component.type === 'page_number') return <div className="document-text" style={style}>1</div>;
    return <div className="document-text" style={style}>{component.text || (component.binding ? `{{${component.binding}}}` : '')}</div>;
  }

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand-lockup">
          <div className="brand-mark"><ScanText size={19} /></div>
          <div><div className="brand-name">docuforge<span>ai</span></div><div className="brand-caption">DOCUMENT STUDIO</div></div>
        </div>
        <div className="topbar-divider" />
        <div className="document-title-group">
          <input className="document-name-input" value={template.name} onChange={(event) => updateTemplate((current) => ({ ...current, name: event.target.value }))} aria-label="Template name" />
          <span className="saved-state"><span className={`status-dot ${connected ? 'online' : ''} ${hasUnsavedChanges ? 'dirty' : ''}`} />{saving ? 'Saving…' : autoSave && autoSavePaused ? 'Autosave paused · edit or save to retry' : connected ? hasUnsavedChanges ? 'Unsaved changes' : 'All changes saved' : hasUnsavedChanges ? 'Local preview · unsaved' : 'Local preview'}</span>
        </div>
        <div className="topbar-actions">
          <button className="icon-button theme-toggle" onClick={() => setAppTheme((current) => current === 'light' ? 'dark' : 'light')} aria-label={`Switch to ${appTheme === 'light' ? 'dark' : 'light'} mode`} title={`Switch to ${appTheme === 'light' ? 'dark' : 'light'} mode`}>
            {appTheme === 'light' ? <Moon size={16} /> : <Sun size={16} />}
          </button>
          <label className="autosave-control" title={connected ? 'Save changes automatically after a short pause' : 'Connect to the API to use autosave'}>
            <input type="checkbox" aria-label="Enable autosave" checked={autoSave} disabled={!connected || loading} onChange={(event) => setAutoSave(event.target.checked)} />
            <span>Autosave</span>
          </label>
          <button className="button button-quiet upload-action" onClick={() => uploadRef.current?.click()} disabled={uploading}><Upload size={15} />{uploading ? 'Uploading…' : 'Upload scan'}</button>
          <input ref={uploadRef} type="file" accept=".pdf,.jpg,.jpeg,.png,.webp,application/pdf,image/jpeg,image/png,image/webp" hidden onChange={(event) => void handleUpload(event.target.files?.[0])} />
          <div className="top-action-separator" />
          <button className="button button-outline" onClick={() => void handleExport('html')} disabled={saving || exporting !== null}><ArrowDownToLine size={15} /> HTML</button>
          <button className="button button-outline" onClick={() => void handleExport('pdf')} disabled={saving || exporting !== null}><FileText size={15} />{exporting === 'pdf' ? 'Preparing…' : 'PDF'}</button>
          <button className="button button-primary" onClick={() => void handleSave()} disabled={saving || loading || !hasUnsavedChanges}><Save size={15} /><span className="save-button-label">{saving ? 'Saving…' : hasUnsavedChanges ? 'Save changes' : 'Saved'}</span></button>
        </div>
      </header>

      <div className="workspace">
        <aside className="left-panel">
          <div className="panel-heading"><span>BUILD</span><button className="icon-button" title="Panel options"><MoreHorizontal size={17} /></button></div>
          <div className="sidebar-section">
            <div className="section-label">INSERT ELEMENT</div>
            <div className="insert-grid">
              <button onClick={() => addComponent('text')}><Type size={17} /><span>Text</span></button>
              <button onClick={() => addComponent('rect')}><Square size={17} /><span>Shape</span></button>
              <button onClick={() => addComponent('line')}><Minus size={17} /><span>Divider</span></button>
              <button onClick={() => addComponent('table')}><Table2 size={17} /><span>Table</span></button>
              <button onClick={() => addComponent('checkbox')}><Check size={17} /><span>Checkbox</span></button>
              <button onClick={() => addComponent('image')}><FileImage size={17} /><span>Image</span></button>
            </div>
          </div>
          <div className="sidebar-section layers-section">
            <div className="section-heading"><span className="section-label">LAYERS</span><span className="layer-count">{template.components.length}</span></div>
            <div className="layer-list">
              {[...template.components].reverse().map((component) => (
                <button key={component.id} className={`layer-item ${selectedId === component.id ? 'active' : ''}`} onClick={() => { setSelectedId(component.id); setInspectorOpen(true); }}>
                  <span className="layer-icon">{component.type === 'text' ? <Type size={14} /> : component.type === 'table' ? <Table2 size={14} /> : component.type === 'line' ? <Minus size={14} /> : component.type === 'rect' ? <Square size={14} /> : component.type === 'image' ? <FileImage size={14} /> : <Check size={14} />}</span>
                  <span className="layer-name">{component.name || component.text || formatLabel(component.type)}</span>
                  <span className="layer-kind">{component.type}</span>
                </button>
              ))}
            </div>
          </div>
          <div className="sidebar-bottom-card">
            <div className="help-icon"><CircleHelp size={16} /></div>
            <div><strong>Working with layers</strong><p>Select an element to edit its content and position.</p></div>
          </div>
        </aside>

        <main className="canvas-workspace">
          <div className="canvas-toolbar">
            <div className="breadcrumb">
              <select className="template-switcher" aria-label="Template library" value={templateId} onChange={(event) => selectTemplate(event.target.value)} disabled={loading || saving}>
                {templates.length ? templates.map((item) => <option key={item.id} value={item.id}>{item.name}</option>) : <option value={templateId}>Local preview</option>}
              </select>
              <span className="breadcrumb-slash">/</span><strong>{template.name}</strong>
            </div>
            <div className="canvas-tools">
              <label className="theme-picker-label" htmlFor="document-palette">Theme</label>
              <select id="document-palette" className="theme-picker" value={selectedPalette} onChange={(event) => {
                const palette = DOCUMENT_PALETTES.find((item) => item.id === event.target.value);
                if (!palette) return;
                updateTemplate((current) => applyDocumentPalette(current, palette));
                setSelectedPalette(palette.id);
                setNotice({ kind: 'success', text: `${palette.name} palette applied. Save the template to keep these colors.` });
              }}>
                <option value="">Choose palette…</option>
                {DOCUMENT_PALETTES.map((palette) => <option key={palette.id} value={palette.id}>{palette.name}</option>)}
              </select>
              <span className="page-size-tag">A4 · 210 × 297 mm</span><span className="toolbar-divider" /><button className="icon-button layers-toggle" title="Layers"><Layers size={16} /></button><button className="icon-button properties-toggle" title="Properties" aria-label="Open properties" aria-expanded={inspectorOpen} onClick={() => setInspectorOpen((current) => !current)}><Settings2 size={16} /></button>
            </div>
          </div>
          {notice && <div className={`notice notice-${notice.kind}`}><span>{notice.text}</span><button onClick={() => setNotice(null)} aria-label="Dismiss"><X size={14} /></button></div>}
          {uploaded && <div className="uploaded-strip uploaded-strip-analysis">
            <FilePlus2 size={15} />
            <span className="uploaded-file"><strong>{uploaded.originalFilename}</strong><small>{analysisJob ? `Analysis ${analysisJob.status}` : 'Ready for AI layout analysis'}</small><small className="analysis-disclosure">Analyzing sends this file to the configured AI provider.</small></span>
            {!analysisJob || analysisJob.status === 'failed' ? <button className="button button-quiet analyze-button" onClick={() => void handleAnalyze()} disabled={startingAnalysis || uploading}><Sparkles size={13} />{startingAnalysis ? 'Starting…' : analysisJob?.status === 'failed' ? 'Retry analysis' : 'Analyze layout'}</button> : null}
            {analysisJob && (analysisJob.status === 'queued' || analysisJob.status === 'running') && <span className="analysis-progress"><LoaderCircle size={13} className="spin" />{analysisJob.status === 'queued' ? 'Waiting in queue' : 'Understanding layout…'}</span>}
            {analysisJob?.status === 'succeeded' && <span className="analysis-complete"><Check size={13} />Template generated</span>}
            <button onClick={() => { setUploaded(null); setAnalysisJob(null); }} aria-label="Dismiss upload"><X size={13} /></button>
          </div>}
          {analysisJob?.status === 'succeeded' && (analysisJob.result?.findings?.length ?? 0) > 0 && <div className="analysis-findings">
            <strong>Review notes</strong>
            {analysisJob.result?.findings?.map((finding, index) => <span key={`${finding.code}-${index}`}>{finding.message}</span>)}
          </div>}
          <div className="canvas-scroll-area">
            <div className="canvas-context-label">
              <span>PAGE 1 OF 1</span>
              <div className="canvas-view-controls">
                <button className="icon-button" aria-label="Undo (⌘/Ctrl+Z)" title="Undo (⌘/Ctrl+Z)" onClick={undo} disabled={!history.past.length}><Undo2 size={17} /></button>
                <button className="icon-button" aria-label="Redo (⌘/Ctrl+Shift+Z)" title="Redo (⌘/Ctrl+Shift+Z)" onClick={redo} disabled={!history.future.length}><Redo2 size={17} /></button>
                <span className="view-control-divider" />
                <button className="icon-button" aria-label="Zoom out" title="Zoom out" onClick={() => setZoom((current) => Math.max(50, current - 10))} disabled={zoom <= 50}><ZoomOut size={17} /></button>
                <span className="zoom-value">{zoom}%</span>
                <button className="icon-button" aria-label="Zoom in" title="Zoom in" onClick={() => setZoom((current) => Math.min(150, current + 10))} disabled={zoom >= 150}><ZoomIn size={17} /></button>
                <button className="fit-page-button" onClick={() => setZoom(100)} title="Fit page to canvas"><Maximize2 size={14} /><span>Fit</span></button>
              </div>
            </div>
            <div className="page-frame" style={zoom === 100 ? undefined : { width: zoom < 100 ? `${zoom}%` : `${8.2 * zoom}px`, maxWidth: 'none' }}>
              <div
                ref={canvasRef}
                className="document-canvas"
                style={{ background: appTheme === 'dark' ? '#171b26' : template.document.background || '#fff', aspectRatio: `${template.document.width} / ${template.document.height}` }}
                onPointerMove={moveDrag}
                onPointerUp={endDrag}
                onPointerCancel={endDrag}
                onPointerDown={() => setSelectedId(null)}
              >
                {template.components.map((component) => (
                  <div
                    key={component.id}
                    className={`component-hitbox ${selectedId === component.id ? 'selected' : ''} ${component.type === 'line' ? 'hitbox-line' : ''}`}
                    style={componentStyle(component)}
                    onPointerDown={(event) => startDrag(event, component)}
                    onClick={(event) => { event.stopPropagation(); setSelectedId(component.id); setInspectorOpen(true); }}
                    title={component.name || component.type}
                  >
                    {renderComponent(component)}
                  </div>
                ))}
              </div>
            </div>
            <div className="canvas-footnote"><Sparkles size={13} /><span>Drag any element to reposition it. Select an element to edit its properties.</span></div>
          </div>
        </main>

        {inspectorOpen && <button className="inspector-backdrop" aria-label="Close properties panel" onClick={() => setInspectorOpen(false)} />}
        <aside className={`right-panel ${inspectorOpen ? 'open' : ''}`}>
          <div className="right-panel-header"><div><span className="panel-eyebrow">PROPERTIES</span><h2>{selected ? (selected.name || formatLabel(selected.type)) : 'Document settings'}</h2></div><button className="icon-button inspector-close" title="Close properties" aria-label="Close properties" onClick={() => setInspectorOpen(false)}><X size={17} /></button></div>
          {selected ? (
            <div className="inspector-content">
              <div className="inspector-section">
                <div className="inspector-section-title"><span>CONTENT</span><span className="component-type-chip">{selected.type}</span></div>
                {selected.type === 'text' || selected.type === 'checkbox' ? <label className="field-label">Text<input className="field-input" value={selected.text ?? ''} onChange={(event) => updateComponent(selected.id, { text: event.target.value })} /></label> : null}
                <label className="field-label">Layer name<input className="field-input" value={selected.name ?? ''} onChange={(event) => updateComponent(selected.id, { name: event.target.value })} /></label>
                {selected.type === 'text' && <label className="field-label">Data binding<input className="field-input" placeholder="e.g. client.name" value={selected.binding ?? ''} onChange={(event) => updateComponent(selected.id, { binding: event.target.value })} /></label>}
                {selected.type === 'image' && <label className="field-label">Image URL<input className="field-input" placeholder="https://…" value={selected.src ?? ''} onChange={(event) => updateComponent(selected.id, { src: event.target.value })} /></label>}
              </div>
              <div className="inspector-section">
                <div className="inspector-section-title"><span>POSITION & SIZE</span><span className="unit-label">MM</span></div>
                <div className="field-grid">
                  <label className="field-label">X<input className="field-input" type="number" min="0" step="0.5" value={selected.x} onChange={(event) => updateComponent(selected.id, { x: Number(event.target.value) })} /></label>
                  <label className="field-label">Y<input className="field-input" type="number" min="0" step="0.5" value={selected.y} onChange={(event) => updateComponent(selected.id, { y: Number(event.target.value) })} /></label>
                  <label className="field-label">Width<input className="field-input" type="number" min="0" step="0.5" value={selected.width} onChange={(event) => updateComponent(selected.id, { width: Number(event.target.value) })} /></label>
                  <label className="field-label">Height<input className="field-input" type="number" min="0" step="0.5" value={selected.height} onChange={(event) => updateComponent(selected.id, { height: Number(event.target.value) })} /></label>
                </div>
              </div>
              <div className="inspector-section">
                <div className="inspector-section-title"><span>APPEARANCE</span><AlignLeft size={14} className="muted-icon" /></div>
                {(selected.type === 'text' || selected.type === 'checkbox' || selected.type === 'page_number') && <>
                  <label className="field-label">Font size <span className="field-value">{selected.style?.fontSize ?? 10} pt</span><input className="range-input" type="range" min="6" max="36" step="0.5" value={selected.style?.fontSize ?? 10} onChange={(event) => updateStyle(selected.id, { fontSize: Number(event.target.value) })} /></label>
                  <label className="field-label">Font weight<select className="field-input" value={selected.style?.fontWeight ?? '400'} onChange={(event) => updateStyle(selected.id, { fontWeight: event.target.value })}><option value="400">Regular</option><option value="500">Medium</option><option value="600">Semibold</option><option value="700">Bold</option></select></label>
                  <label className="field-label">Text alignment<select className="field-input" value={selected.style?.textAlign ?? 'left'} onChange={(event) => updateStyle(selected.id, { textAlign: event.target.value as ComponentStyle['textAlign'] })}><option value="left">Left</option><option value="center">Center</option><option value="right">Right</option></select></label>
                </>}
                <div className="color-fields">
                  <label className="field-label">Text / border color<div className="color-input-wrap"><input type="color" value={selected.style?.color ?? selected.style?.borderColor ?? '#334155'} onChange={(event) => updateStyle(selected.id, selected.type === 'text' ? { color: event.target.value } : { borderColor: event.target.value })} /><input className="field-input" value={selected.style?.color ?? selected.style?.borderColor ?? '#334155'} onChange={(event) => updateStyle(selected.id, selected.type === 'text' ? { color: event.target.value } : { borderColor: event.target.value })} /></div></label>
                  {(selected.type === 'rect' || selected.type === 'table') && <label className="field-label">Fill color<div className="color-input-wrap"><input type="color" value={selected.style?.background ?? '#ffffff'} onChange={(event) => updateStyle(selected.id, { background: event.target.value })} /><input className="field-input" value={selected.style?.background ?? ''} placeholder="transparent" onChange={(event) => updateStyle(selected.id, { background: event.target.value })} /></div></label>}
                </div>
              </div>
              <div className="inspector-footer"><button className="button button-danger-quiet" onClick={removeSelected}><Trash2 size={14} />Delete element</button><span>Changes are local until saved.</span></div>
            </div>
          ) : (
            <div className="inspector-content document-settings">
              <div className="inspector-section"><div className="inspector-section-title"><span>PAGE</span></div><div className="field-grid"><label className="field-label">Width<input className="field-input" type="number" value={template.document.width} onChange={(event) => updateTemplate((current) => ({ ...current, document: { ...current.document, width: Number(event.target.value) } }))} /></label><label className="field-label">Height<input className="field-input" type="number" value={template.document.height} onChange={(event) => updateTemplate((current) => ({ ...current, document: { ...current.document, height: Number(event.target.value) } }))} /></label></div><label className="field-label">Background<div className="color-input-wrap"><input type="color" value={template.document.background || '#ffffff'} onChange={(event) => updateTemplate((current) => ({ ...current, document: { ...current.document, background: event.target.value } }))} /><input className="field-input" value={template.document.background} onChange={(event) => updateTemplate((current) => ({ ...current, document: { ...current.document, background: event.target.value } }))} /></div></label></div>
              <div className="empty-inspector"><div className="empty-inspector-icon"><Settings2 size={20} /></div><strong>No element selected</strong><p>Select an element on the page or choose a layer to inspect its properties.</p></div>
            </div>
          )}
        </aside>
      </div>
      <footer className="statusbar"><span><span className={`status-dot ${connected ? 'online' : ''}`} />{connected ? 'Connected to local API' : 'Preview mode · API unavailable'}</span><span>{loading ? <><LoaderCircle size={12} className="spin" /> Loading workspace</> : analysisJob?.status === 'running' ? 'AI analysis in progress' : 'A4 document · millimeter units'}</span><span>DocuForge AI · MVP 0.2</span></footer>
    </div>
  );
}

export default App;
