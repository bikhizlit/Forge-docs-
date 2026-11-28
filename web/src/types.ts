export type ComponentType = 'text' | 'image' | 'rect' | 'line' | 'table' | 'checkbox' | 'page_number';

export interface ComponentStyle {
  fontFamily?: string;
  fontSize?: number;
  fontWeight?: string;
  color?: string;
  background?: string;
  textAlign?: 'left' | 'center' | 'right';
  borderColor?: string;
  borderWidth?: number;
  padding?: number;
  lineHeight?: number;
  borderRadius?: number;
}

export interface DocumentComponent {
  id: string;
  type: ComponentType;
  name?: string;
  x: number;
  y: number;
  width: number;
  height: number;
  text?: string;
  binding?: string;
  src?: string;
  columns?: string[];
  rows?: string[][];
  checked?: boolean;
  style?: ComponentStyle;
}

export interface DocumentTemplate {
  version: number;
  name: string;
  description?: string;
  document: {
    width: number;
    height: number;
    unit: 'mm';
    orientation: 'portrait' | 'landscape';
    background: string;
  };
  components: DocumentComponent[];
  variables?: Record<string, unknown>;
}

export interface TemplateRecord {
  id: string;
  clientId?: string;
  name: string;
  description: string;
  documentType: string;
  template: DocumentTemplate;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface DocumentRecord {
  id: string;
  originalFilename: string;
  mimeType: string;
  fileSize: number;
  status: string;
  createdAt: string;
}


export interface AnalysisFinding {
  code: string;
  message: string;
  page?: number;
  confidence?: number;
}

export interface AnalysisResult {
  documentType: string;
  template: DocumentTemplate;
  confidence: number;
  findings?: AnalysisFinding[];
}

export interface AnalysisJob {
  id: string;
  documentId: string;
  status: 'queued' | 'running' | 'succeeded' | 'failed';
  provider: string;
  templateId?: string;
  result?: AnalysisResult;
  errorMessage?: string;
  createdAt: string;
  startedAt?: string;
  completedAt?: string;
}
