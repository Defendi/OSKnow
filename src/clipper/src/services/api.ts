import type { CaptureMode } from '@/extractors/capture';
import { z } from 'zod';

export const DEFAULT_INSTANCE_URL = 'http://localhost:8080';
const INSTANCE_URL_KEY = 'osknow_clipper_instance_url';

export const WorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
});
export type ClipperWorkspace = z.infer<typeof WorkspaceSchema>;

export const NotebookSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  collection_id: z.string(),
  name: z.string(),
  effective_access: z.string().optional(),
});
export type ClipperNotebook = z.infer<typeof NotebookSchema>;

export const SessionSchema = z.object({
  user: z.object({
    id: z.string(),
    email: z.string(),
    name: z.string(),
  }),
  workspace: WorkspaceSchema.nullable().optional(),
});
export type ClipperSession = z.infer<typeof SessionSchema>;

export interface CaptureSubmissionPayload {
  notebook_id: string;
  title: string;
  content: string;
  notes?: string;
  tags: string[];
  categories: string[];
  source_url: string;
  domain: string;
  captured_at: string;
  mode: CaptureMode;
}

export class ClipperApiError extends Error {
  public readonly status: number;
  public readonly isNetworkError: boolean;

  constructor(status: number, message: string, isNetworkError = false) {
    super(message);
    this.name = 'ClipperApiError';
    this.status = status;
    this.isNetworkError = isNetworkError;
  }

  get isUnauthorized(): boolean {
    return this.status === 401;
  }
}

export function validateInstanceUrl(raw: string): string {
  const trimmed = raw.trim().replace(/\/+$/, '');
  const parsed = new URL(trimmed);
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    throw new Error('A URL da instância deve usar http:// ou https://');
  }
  return parsed.toString().replace(/\/+$/, '');
}

export function getStoredInstanceUrl(): string {
  try {
    const raw = window.localStorage.getItem(INSTANCE_URL_KEY);
    if (!raw) return DEFAULT_INSTANCE_URL;
    return validateInstanceUrl(raw);
  } catch {
    return DEFAULT_INSTANCE_URL;
  }
}

export function setStoredInstanceUrl(raw: string): string {
  const valid = validateInstanceUrl(raw);
  try {
    window.localStorage.setItem(INSTANCE_URL_KEY, valid);
  } catch {
    // Ignora falha em ambiente sem localStorage.
  }
  return valid;
}

export function isNotebookWritable(notebook: Pick<ClipperNotebook, 'effective_access'>): boolean {
  return notebook.effective_access === 'Leitura e Edição';
}

export function filterWritableNotebooks(notebooks: ClipperNotebook[]): ClipperNotebook[] {
  return notebooks.filter((nb) => isNotebookWritable(nb));
}

export class ClipperApiClient {
  private readonly fetcher: typeof fetch;
  private readonly baseUrl: string;

  constructor(baseUrl = DEFAULT_INSTANCE_URL, fetcher: typeof fetch = fetch.bind(globalThis)) {
    this.baseUrl = validateInstanceUrl(baseUrl);
    this.fetcher = fetcher;
  }

  public getLoginUrl(): string {
    return `${this.baseUrl}/login`;
  }

  private async request<T>(path: string, schema: z.ZodType<T>, init: RequestInit = {}): Promise<T> {
    const headers = new Headers(init.headers);
    if (init.body !== undefined && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }

    let response: Response;
    try {
      response = await this.fetcher(`${this.baseUrl}${path}`, {
        ...init,
        headers,
        credentials: 'include',
      });
    } catch {
      throw new ClipperApiError(0, 'Sem conexão com o servidor OSKnow.', true);
    }

    if (!response.ok) {
      let message = `Erro HTTP ${response.status}`;
      try {
        const body: unknown = await response.json();
        if (typeof body === 'object' && body !== null && 'error' in body) {
          const errVal = (body as { error: unknown }).error;
          if (typeof errVal === 'string' && errVal.trim() !== '') {
            message = errVal;
          }
        }
      } catch {
        // Mantém mensagem padrão quando o erro não traz JSON.
      }
      throw new ClipperApiError(response.status, message, response.status >= 500);
    }

    const data: unknown = await response.json();
    return schema.parse(data);
  }

  public checkSession(): Promise<ClipperSession> {
    return this.request('/auth/me', SessionSchema);
  }

  public async listWorkspaces(): Promise<ClipperWorkspace[]> {
    const res = await this.request(
      '/api/v1/workspaces',
      z.object({
        workspaces: z
          .array(WorkspaceSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.workspaces;
  }

  public async listNotebooks(workspaceId: string): Promise<ClipperNotebook[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks`,
      z.object({
        notebooks: z
          .array(NotebookSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.notebooks;
  }

  public async sendCapture(
    workspaceId: string,
    payload: CaptureSubmissionPayload,
  ): Promise<unknown> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/clipper/captures`,
      z.unknown(),
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    );
  }
}
