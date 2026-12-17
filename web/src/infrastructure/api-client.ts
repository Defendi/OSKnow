import {
  type Collection,
  CollectionSchema,
  type DocumentItem,
  DocumentSchema,
  type DocumentVersion,
  DocumentVersionSchema,
  type ImportBatch,
  type ImportBatchDetail,
  ImportBatchDetailSchema,
  ImportBatchSchema,
  type ImportJob,
  ImportJobSchema,
  type Notebook,
  NotebookSchema,
  type SessionResponse,
  SessionResponseSchema,
  type Workspace,
  WorkspaceSchema,
} from '@/domain/models';
import { z } from 'zod';

export class ApiError extends Error {
  public readonly status: number;
  public readonly code: string;

  constructor(status: number, message: string, code = 'API_ERROR') {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }

  get isUnauthorized(): boolean {
    return this.status === 401;
  }

  get isForbidden(): boolean {
    return this.status === 403;
  }

  get isNotFound(): boolean {
    return this.status === 404;
  }

  get isConflict(): boolean {
    return this.status === 409;
  }
}

const ErrorPayloadSchema = z.object({
  error: z.string().optional(),
  message: z.string().optional(),
});

export class ApiClient {
  private readonly fetcher: typeof fetch;
  private readonly baseUrl: string;

  constructor(fetcher: typeof fetch = fetch.bind(globalThis), baseUrl = '') {
    this.fetcher = fetcher;
    this.baseUrl = baseUrl;
  }

  private async request<T>(
    path: string,
    schema: z.ZodType<T, z.ZodTypeDef, unknown>,
    init: RequestInit = {},
  ): Promise<T> {
    const headers = new Headers(init.headers);
    if (
      init.body !== undefined &&
      !(init.body instanceof FormData) &&
      !headers.has('Content-Type')
    ) {
      headers.set('Content-Type', 'application/json');
    }

    const response = await this.fetcher(`${this.baseUrl}${path}`, {
      ...init,
      headers,
      credentials: 'include',
    });

    if (!response.ok) {
      let message = `Erro HTTP ${response.status}`;
      try {
        const rawError: unknown = await response.json();
        const parsedError = ErrorPayloadSchema.safeParse(rawError);
        if (parsedError.success) {
          message = parsedError.data.error ?? parsedError.data.message ?? message;
        }
      } catch {
        // Mantém mensagem padrão quando o corpo de erro não é JSON.
      }
      throw new ApiError(response.status, message, mapStatusToCode(response.status));
    }

    if (response.status === 204) {
      return schema.parse(undefined);
    }

    const rawData: unknown = await response.json();
    return schema.parse(rawData);
  }

  private async requestVoid(path: string, init: RequestInit = {}): Promise<void> {
    const headers = new Headers(init.headers);
    if (
      init.body !== undefined &&
      !(init.body instanceof FormData) &&
      !headers.has('Content-Type')
    ) {
      headers.set('Content-Type', 'application/json');
    }

    const response = await this.fetcher(`${this.baseUrl}${path}`, {
      ...init,
      headers,
      credentials: 'include',
    });

    if (!response.ok) {
      let message = `Erro HTTP ${response.status}`;
      try {
        const rawError: unknown = await response.json();
        const parsedError = ErrorPayloadSchema.safeParse(rawError);
        if (parsedError.success) {
          message = parsedError.data.error ?? parsedError.data.message ?? message;
        }
      } catch {
        // Ignora erro de parse em respostas sem JSON.
      }
      throw new ApiError(response.status, message, mapStatusToCode(response.status));
    }
  }

  public getSession(): Promise<SessionResponse> {
    return this.request('/auth/me', SessionResponseSchema);
  }

  public login(email: string, password: string): Promise<SessionResponse> {
    return this.request('/auth/login', SessionResponseSchema, {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  }

  public register(name: string, email: string, password: string): Promise<SessionResponse> {
    return this.request('/auth/register', SessionResponseSchema, {
      method: 'POST',
      body: JSON.stringify({ name, email, password }),
    });
  }

  public logout(): Promise<void> {
    return this.requestVoid('/auth/logout', { method: 'POST' });
  }

  public async listWorkspaces(): Promise<Workspace[]> {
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

  public async createWorkspace(name: string): Promise<Workspace> {
    const res = await this.request('/api/v1/workspaces', z.object({ workspace: WorkspaceSchema }), {
      method: 'POST',
      body: JSON.stringify({ name }),
    });
    return res.workspace;
  }

  public async listCollections(workspaceId: string): Promise<Collection[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/collections`,
      z.object({
        collections: z
          .array(CollectionSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.collections;
  }

  public async createCollection(
    workspaceId: string,
    name: string,
    description = '',
  ): Promise<Collection> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/collections`,
      z.object({ collection: CollectionSchema }),
      {
        method: 'POST',
        body: JSON.stringify({ name, description }),
      },
    );
    return res.collection;
  }

  public async updateCollection(
    workspaceId: string,
    collectionId: string,
    name: string,
    description = '',
  ): Promise<Collection> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/collections/${encodeURIComponent(collectionId)}`,
      z.object({ collection: CollectionSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ name, description }),
      },
    );
    return res.collection;
  }

  public deleteCollection(workspaceId: string, collectionId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/collections/${encodeURIComponent(collectionId)}`,
      { method: 'DELETE' },
    );
  }

  public async listNotebooks(workspaceId: string): Promise<Notebook[]> {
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

  public async createNotebook(
    workspaceId: string,
    collectionId: string,
    name: string,
    description = '',
  ): Promise<Notebook> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks`,
      z.object({ notebook: NotebookSchema }),
      {
        method: 'POST',
        body: JSON.stringify({ collection_id: collectionId, name, description }),
      },
    );
    return res.notebook;
  }

  public async updateNotebook(
    workspaceId: string,
    notebookId: string,
    name: string,
    description = '',
  ): Promise<Notebook> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks/${encodeURIComponent(notebookId)}`,
      z.object({ notebook: NotebookSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ name, description }),
      },
    );
    return res.notebook;
  }

  public deleteNotebook(workspaceId: string, notebookId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks/${encodeURIComponent(notebookId)}`,
      { method: 'DELETE' },
    );
  }

  public async listDocuments(workspaceId: string, notebookId: string): Promise<DocumentItem[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks/${encodeURIComponent(notebookId)}/documents`,
      z.object({
        documents: z
          .array(DocumentSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.documents;
  }

  public async getDocument(workspaceId: string, documentId: string): Promise<DocumentItem> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}`,
      z.object({ document: DocumentSchema }),
    );
    return res.document;
  }

  public async createDocument(
    workspaceId: string,
    notebookId: string,
    payload: {
      title: string;
      content: string;
      content_format?: string;
      origin?: string;
      tags?: string[];
    },
  ): Promise<DocumentItem> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks/${encodeURIComponent(notebookId)}/documents`,
      z.object({ document: DocumentSchema }),
      {
        method: 'POST',
        body: JSON.stringify({
          title: payload.title,
          content: payload.content,
          content_format: payload.content_format ?? 'markdown',
          origin: payload.origin ?? 'manual',
          categories: [],
          tags: payload.tags ?? [],
        }),
      },
    );
    return res.document;
  }

  public async updateDocument(
    workspaceId: string,
    documentId: string,
    payload: {
      base_version: number;
      title: string;
      content: string;
      content_format?: string;
      tags?: string[];
    },
  ): Promise<DocumentItem> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}`,
      z.object({ document: DocumentSchema }),
      {
        method: 'PUT',
        body: JSON.stringify({
          base_version: payload.base_version,
          title: payload.title,
          content: payload.content,
          content_format: payload.content_format ?? 'markdown',
          origin: 'manual',
          categories: [],
          tags: payload.tags ?? [],
        }),
      },
    );
    return res.document;
  }

  public deleteDocument(workspaceId: string, documentId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}`,
      { method: 'DELETE' },
    );
  }

  public async listDocumentVersions(
    workspaceId: string,
    documentId: string,
  ): Promise<DocumentVersion[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/versions`,
      z.object({
        versions: z
          .array(DocumentVersionSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.versions;
  }

  public async getDocumentVersion(
    workspaceId: string,
    documentId: string,
    versionNumber: number,
  ): Promise<DocumentVersion> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/versions/${versionNumber}`,
      z.object({ version: DocumentVersionSchema }),
    );
    return res.version;
  }

  public async uploadImportBatch(
    workspaceId: string,
    notebookId: string,
    files: File[],
  ): Promise<ImportBatchDetail> {
    const formData = new FormData();
    for (const file of files) {
      formData.append('files', file);
    }

    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/notebooks/${encodeURIComponent(notebookId)}/imports`,
      ImportBatchDetailSchema,
      {
        method: 'POST',
        body: formData,
      },
    );
  }

  public async listImportBatches(workspaceId: string): Promise<ImportBatch[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/imports`,
      z.object({
        batches: z
          .array(ImportBatchSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.batches;
  }

  public async getImportBatch(workspaceId: string, batchId: string): Promise<ImportBatchDetail> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/imports/${encodeURIComponent(batchId)}`,
      ImportBatchDetailSchema,
    );
  }

  public async retryImportJob(
    workspaceId: string,
    batchId: string,
    jobId: string,
  ): Promise<{ job: ImportJob; requeued: boolean }> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/imports/${encodeURIComponent(batchId)}/jobs/${encodeURIComponent(jobId)}/retry`,
      z.object({
        job: ImportJobSchema,
        requeued: z.boolean().optional().default(true),
      }),
      { method: 'POST' },
    );
  }
}

function mapStatusToCode(status: number): string {
  switch (status) {
    case 401:
      return 'UNAUTHORIZED';
    case 403:
      return 'FORBIDDEN';
    case 404:
      return 'NOT_FOUND';
    case 409:
      return 'CONFLICT';
    default:
      return 'API_ERROR';
  }
}
