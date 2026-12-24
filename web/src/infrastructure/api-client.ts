import {
  type APIKey,
  type APIKeyCreated,
  APIKeyCreatedSchema,
  APIKeySchema,
  type AdminConnection,
  AdminConnectionSchema,
  type AdminQuotaItem,
  AdminQuotaItemSchema,
  type AdminUser,
  type AdminUserList,
  AdminUserListSchema,
  AdminUserSchema,
  type AdminWorkspace,
  type AdminWorkspaceMember,
  AdminWorkspaceMemberSchema,
  AdminWorkspaceSchema,
  type AuthProviders,
  AuthProvidersSchema,
  type Collection,
  CollectionSchema,
  type CreateConnectionResult,
  CreateConnectionResultSchema,
  type DLQInspectResponse,
  DLQInspectResponseSchema,
  type DLQReprocessResult,
  DLQReprocessResultSchema,
  type DocumentDiff,
  DocumentDiffSchema,
  type DocumentItem,
  type DocumentRelation,
  DocumentRelationSchema,
  DocumentSchema,
  type DocumentVersion,
  DocumentVersionSchema,
  type ImportBatch,
  type ImportBatchDetail,
  ImportBatchDetailSchema,
  ImportBatchSchema,
  type ImportJob,
  ImportJobSchema,
  type MCPToken,
  type MCPTokenCreated,
  MCPTokenCreatedSchema,
  MCPTokenSchema,
  type MCPTokenScopes,
  type MoveDocumentsResult,
  MoveDocumentsResultSchema,
  type Notebook,
  NotebookSchema,
  type OpsOverview,
  OpsOverviewSchema,
  type RestoreDocumentResult,
  RestoreDocumentResultSchema,
  type RevokeConnectionResult,
  RevokeConnectionResultSchema,
  type SearchMode,
  type SearchResponse,
  SearchResponseSchema,
  type SessionResponse,
  SessionResponseSchema,
  type UpdateQuotaResult,
  UpdateQuotaResultSchema,
  type UsabilityAnalytics,
  UsabilityAnalyticsSchema,
  type UserProfile,
  UserProfileSchema,
  type UserWorkspaceMembership,
  UserWorkspaceMembershipSchema,
  type Workspace,
  type WorkspaceImpact,
  WorkspaceImpactSchema,
  type WorkspaceMember,
  WorkspaceMemberSchema,
  type WorkspaceQuota,
  WorkspaceQuotaSchema,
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

  private async request<T>(path: string, schema: z.ZodType<T>, init: RequestInit = {}): Promise<T> {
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

  public getAuthProviders(): Promise<AuthProviders> {
    return this.request('/auth/providers', AuthProvidersSchema);
  }

  public login(email: string, password: string): Promise<SessionResponse> {
    return this.request('/auth/login', SessionResponseSchema, {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  }

  public loginLLDAP(username: string, password: string): Promise<SessionResponse> {
    return this.request('/auth/lldap/login', SessionResponseSchema, {
      method: 'POST',
      body: JSON.stringify({ username, password }),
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

  public async getProfile(): Promise<UserProfile> {
    const res = await this.request('/api/v1/me', z.object({ user: UserProfileSchema }));
    return res.user;
  }

  public async updateProfile(payload: {
    name: string;
    avatar_url?: string;
    contact_email?: string;
    job_title?: string;
    bio?: string;
  }): Promise<UserProfile> {
    const res = await this.request('/api/v1/me', z.object({ user: UserProfileSchema }), {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
    return res.user;
  }

  public async uploadAvatar(file: File): Promise<string> {
    const formData = new FormData();
    formData.append('avatar', file);
    const res = await this.request('/api/v1/me/avatar', z.object({ avatar_url: z.string() }), {
      method: 'POST',
      body: formData,
    });
    return res.avatar_url;
  }

  public async changePassword(currentPassword: string, newPassword: string): Promise<void> {
    await this.request('/api/v1/me/password', z.object({ status: z.string() }), {
      method: 'POST',
      body: JSON.stringify({
        current_password: currentPassword,
        new_password: newPassword,
      }),
    });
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

  public async createWorkspace(name: string, description = ''): Promise<Workspace> {
    const res = await this.request('/api/v1/workspaces', z.object({ workspace: WorkspaceSchema }), {
      method: 'POST',
      body: JSON.stringify({ name, description }),
    });
    return res.workspace;
  }

  public async updateWorkspace(
    workspaceId: string,
    name: string,
    description = '',
  ): Promise<Workspace> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}`,
      z.object({ workspace: WorkspaceSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ name, description }),
      },
    );
    return res.workspace;
  }

  public deleteWorkspace(workspaceId: string): Promise<void> {
    return this.requestVoid(`/api/v1/workspaces/${encodeURIComponent(workspaceId)}`, {
      method: 'DELETE',
    });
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

  public async moveDocuments(
    workspaceId: string,
    documentIds: string[],
    targetNotebookId: string,
  ): Promise<MoveDocumentsResult> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/move`,
      MoveDocumentsResultSchema,
      {
        method: 'POST',
        body: JSON.stringify({
          document_ids: documentIds,
          target_notebook_id: targetNotebookId,
        }),
      },
    );
  }

  public async diffDocumentVersions(
    workspaceId: string,
    documentId: string,
    fromVersion: number,
    toVersion: number,
  ): Promise<DocumentDiff> {
    const qs = new URLSearchParams({
      from: String(fromVersion),
      to: String(toVersion),
    });
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/versions/diff?${qs.toString()}`,
      DocumentDiffSchema,
    );
  }

  public async restoreDocumentVersion(
    workspaceId: string,
    documentId: string,
    versionNumber: number,
  ): Promise<RestoreDocumentResult> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/versions/${versionNumber}/restore`,
      RestoreDocumentResultSchema,
      { method: 'POST' },
    );
  }

  public async listDocumentRelations(
    workspaceId: string,
    documentId: string,
  ): Promise<DocumentRelation[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/relations`,
      z.object({
        relations: z
          .array(DocumentRelationSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.relations;
  }

  public async createDocumentRelation(
    workspaceId: string,
    documentId: string,
    targetDocumentId: string,
    relationType = 'related',
  ): Promise<DocumentRelation> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/relations`,
      z.object({ relation: DocumentRelationSchema }),
      {
        method: 'POST',
        body: JSON.stringify({
          target_document_id: targetDocumentId,
          relation_type: relationType,
        }),
      },
    );
    return res.relation;
  }

  public deleteDocumentRelation(
    workspaceId: string,
    documentId: string,
    relationId: string,
  ): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/relations/${encodeURIComponent(relationId)}`,
      { method: 'DELETE' },
    );
  }

  public async downloadDocumentOriginal(
    workspaceId: string,
    documentId: string,
  ): Promise<{ blob: Blob; filename: string }> {
    const response = await this.fetcher(
      `${this.baseUrl}/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/original`,
      { credentials: 'include' },
    );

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

    const disposition = response.headers.get('Content-Disposition') ?? '';
    const match = /filename="([^"]+)"/i.exec(disposition);
    const filename = match?.[1] ?? 'original';
    const blob = await response.blob();
    return { blob, filename };
  }

  public async searchDocuments(
    workspaceId: string,
    params: {
      query: string;
      mode: SearchMode;
      notebook_id?: string;
      tag?: string;
      origin?: string;
      limit?: number;
      offset?: number;
    },
  ): Promise<SearchResponse> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/search`,
      SearchResponseSchema,
      {
        method: 'POST',
        body: JSON.stringify({
          query: params.query,
          mode: params.mode,
          notebook_id: params.notebook_id || null,
          tag: params.tag || null,
          origin: params.origin || null,
          limit: params.limit ?? 20,
          offset: params.offset ?? 0,
        }),
      },
    );
  }

  public async listAPIKeys(workspaceId: string): Promise<APIKey[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/api-keys`,
      z.object({
        api_keys: z
          .array(APIKeySchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.api_keys;
  }

  public async createAPIKey(
    workspaceId: string,
    payload: {
      name: string;
      scopes: string[];
      read_only: boolean;
      expires_at?: string | null;
    },
  ): Promise<APIKeyCreated> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/api-keys`,
      APIKeyCreatedSchema,
      {
        method: 'POST',
        body: JSON.stringify({
          name: payload.name,
          scopes: payload.scopes,
          read_only: payload.read_only,
          expires_at: payload.expires_at ?? null,
        }),
      },
    );
  }

  public async rotateAPIKey(workspaceId: string, keyId: string): Promise<APIKeyCreated> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/api-keys/${encodeURIComponent(keyId)}/rotate`,
      APIKeyCreatedSchema,
      { method: 'POST' },
    );
  }

  public revokeAPIKey(workspaceId: string, keyId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/api-keys/${encodeURIComponent(keyId)}`,
      { method: 'DELETE' },
    );
  }

  public async listMCPTokens(workspaceId: string): Promise<MCPToken[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/mcp-tokens`,
      z.object({
        mcp_tokens: z
          .array(MCPTokenSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.mcp_tokens;
  }

  public async createMCPToken(
    workspaceId: string,
    payload: {
      name: string;
      scopes: MCPTokenScopes;
      read_only: boolean;
      expires_at?: string | null;
    },
  ): Promise<MCPTokenCreated> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/mcp-tokens`,
      MCPTokenCreatedSchema,
      {
        method: 'POST',
        body: JSON.stringify({
          name: payload.name,
          scopes: payload.scopes,
          read_only: payload.read_only,
          expires_at: payload.expires_at ?? null,
        }),
      },
    );
  }

  public async rotateMCPToken(workspaceId: string, tokenId: string): Promise<MCPTokenCreated> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/mcp-tokens/${encodeURIComponent(tokenId)}/rotate`,
      MCPTokenCreatedSchema,
      { method: 'POST' },
    );
  }

  public revokeMCPToken(workspaceId: string, tokenId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/mcp-tokens/${encodeURIComponent(tokenId)}`,
      { method: 'DELETE' },
    );
  }

  public async getWorkspaceQuota(workspaceId: string): Promise<WorkspaceQuota> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/quota`,
      WorkspaceQuotaSchema,
    );
  }

  public async getOpsOverview(): Promise<OpsOverview> {
    return this.request('/api/v1/ops/overview', OpsOverviewSchema);
  }

  public async inspectDLQ(queue: string, limit = 10): Promise<DLQInspectResponse> {
    const qs = new URLSearchParams({ queue, limit: String(limit) });
    return this.request(`/api/v1/ops/dlq?${qs.toString()}`, DLQInspectResponseSchema);
  }

  public async reprocessDLQ(queue: string, count = 10): Promise<DLQReprocessResult> {
    return this.request('/api/v1/ops/dlq/reprocess', DLQReprocessResultSchema, {
      method: 'POST',
      body: JSON.stringify({ queue, count }),
    });
  }

  // --- Painel Administrativo (/api/v1/admin/*) ---

  public async listAdminUsers(filters?: {
    q?: string;
    provider?: string;
    role?: string;
    status?: string;
    limit?: number;
    offset?: number;
  }): Promise<AdminUserList> {
    const qs = new URLSearchParams();
    if (filters?.q) qs.set('q', filters.q);
    if (filters?.provider) qs.set('provider', filters.provider);
    if (filters?.role) qs.set('role', filters.role);
    if (filters?.status) qs.set('status', filters.status);
    if (filters?.limit) qs.set('limit', String(filters.limit));
    if (filters?.offset) qs.set('offset', String(filters.offset));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return this.request(`/api/v1/admin/users${suffix}`, AdminUserListSchema);
  }

  public async updateAdminUserStatus(userId: string, isActive: boolean): Promise<AdminUser> {
    const res = await this.request(
      `/api/v1/admin/users/${encodeURIComponent(userId)}/status`,
      z.object({ user: AdminUserSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ is_active: isActive }),
      },
    );
    return res.user;
  }

  public async listAdminUserWorkspaces(userId: string): Promise<UserWorkspaceMembership[]> {
    const res = await this.request(
      `/api/v1/admin/users/${encodeURIComponent(userId)}/workspaces`,
      z.object({
        memberships: z
          .array(UserWorkspaceMembershipSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.memberships;
  }

  public async addAdminUserWorkspace(
    userId: string,
    workspaceId: string,
    role: 'Administrador' | 'Membro',
  ): Promise<UserWorkspaceMembership> {
    const res = await this.request(
      `/api/v1/admin/users/${encodeURIComponent(userId)}/workspaces`,
      z.object({ membership: UserWorkspaceMembershipSchema }),
      {
        method: 'POST',
        body: JSON.stringify({ workspace_id: workspaceId, role }),
      },
    );
    return res.membership;
  }

  public async updateAdminUserWorkspaceRole(
    userId: string,
    workspaceId: string,
    role: 'Administrador' | 'Membro',
  ): Promise<UserWorkspaceMembership> {
    const res = await this.request(
      `/api/v1/admin/users/${encodeURIComponent(userId)}/workspaces/${encodeURIComponent(workspaceId)}`,
      z.object({ membership: UserWorkspaceMembershipSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ role }),
      },
    );
    return res.membership;
  }

  public removeAdminUserWorkspace(
    userId: string,
    workspaceId: string,
    force = false,
  ): Promise<void> {
    const qs = force ? '?force=true' : '';
    return this.requestVoid(
      `/api/v1/admin/users/${encodeURIComponent(userId)}/workspaces/${encodeURIComponent(workspaceId)}${qs}`,
      { method: 'DELETE' },
    );
  }

  public async listAdminQuotas(): Promise<AdminQuotaItem[]> {
    const res = await this.request(
      '/api/v1/admin/quotas',
      z.object({
        quotas: z
          .array(AdminQuotaItemSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.quotas;
  }

  public async updateAdminQuota(
    workspaceId: string,
    maxDocuments: number,
    storageLimitBytes?: number,
  ): Promise<UpdateQuotaResult> {
    return this.request(
      `/api/v1/admin/quotas/${encodeURIComponent(workspaceId)}`,
      UpdateQuotaResultSchema,
      {
        method: 'PUT',
        body: JSON.stringify({
          max_documents: maxDocuments,
          ...(storageLimitBytes !== undefined ? { storage_limit_bytes: storageLimitBytes } : {}),
        }),
      },
    );
  }

  public async listAdminWorkspaces(filters?: {
    q?: string;
    status?: string;
  }): Promise<AdminWorkspace[]> {
    const qs = new URLSearchParams();
    if (filters?.q) qs.set('q', filters.q);
    if (filters?.status) qs.set('status', filters.status);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    const res = await this.request(
      `/api/v1/admin/workspaces${suffix}`,
      z.object({
        workspaces: z
          .array(AdminWorkspaceSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.workspaces;
  }

  public async createAdminWorkspace(payload: {
    name: string;
    description?: string;
    max_documents?: number;
    owner_user_id?: string;
  }): Promise<AdminWorkspace> {
    const res = await this.request(
      '/api/v1/admin/workspaces',
      z.object({ workspace: AdminWorkspaceSchema }),
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    );
    return res.workspace;
  }

  public async updateAdminWorkspace(
    workspaceId: string,
    payload: {
      name?: string;
      description?: string;
      max_documents?: number;
      status?: 'active' | 'suspended';
    },
  ): Promise<AdminWorkspace> {
    const res = await this.request(
      `/api/v1/admin/workspaces/${encodeURIComponent(workspaceId)}`,
      z.object({ workspace: AdminWorkspaceSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify(payload),
      },
    );
    return res.workspace;
  }

  public async updateAdminWorkspaceStatus(
    workspaceId: string,
    status: 'active' | 'suspended',
  ): Promise<AdminWorkspace> {
    const res = await this.request(
      `/api/v1/admin/workspaces/${encodeURIComponent(workspaceId)}/status`,
      z.object({ workspace: AdminWorkspaceSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      },
    );
    return res.workspace;
  }

  public getAdminWorkspaceImpact(workspaceId: string): Promise<WorkspaceImpact> {
    return this.request(
      `/api/v1/admin/workspaces/${encodeURIComponent(workspaceId)}/impact`,
      WorkspaceImpactSchema,
    );
  }

  public async listAdminWorkspaceMembers(workspaceId: string): Promise<AdminWorkspaceMember[]> {
    const res = await this.request(
      `/api/v1/admin/workspaces/${encodeURIComponent(workspaceId)}/members`,
      z.object({
        members: z
          .array(AdminWorkspaceMemberSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.members;
  }

  public async listWorkspaceMembers(workspaceId: string): Promise<WorkspaceMember[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members`,
      z.object({
        members: z
          .array(WorkspaceMemberSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.members;
  }

  public async addWorkspaceMember(
    workspaceId: string,
    email: string,
    role: 'Administrador' | 'Membro',
  ): Promise<WorkspaceMember> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members`,
      z.object({ member: WorkspaceMemberSchema }),
      {
        method: 'POST',
        body: JSON.stringify({ email, role }),
      },
    );
    return res.member;
  }

  public async updateWorkspaceMemberRole(
    workspaceId: string,
    memberUserId: string,
    role: 'Administrador' | 'Membro',
  ): Promise<WorkspaceMember> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(memberUserId)}`,
      z.object({ member: WorkspaceMemberSchema }),
      {
        method: 'PATCH',
        body: JSON.stringify({ role }),
      },
    );
    return res.member;
  }

  public removeWorkspaceMember(workspaceId: string, memberUserId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(memberUserId)}`,
      { method: 'DELETE' },
    );
  }

  public deleteAdminWorkspace(workspaceId: string, confirmName: string): Promise<void> {
    return this.requestVoid(`/api/v1/admin/workspaces/${encodeURIComponent(workspaceId)}`, {
      method: 'DELETE',
      body: JSON.stringify({ confirm_name: confirmName }),
    });
  }

  public async listAdminConnections(filters?: {
    type?: string;
    workspace_id?: string;
    status?: string;
    scope?: string;
  }): Promise<AdminConnection[]> {
    const qs = new URLSearchParams();
    if (filters?.type) qs.set('type', filters.type);
    if (filters?.workspace_id) qs.set('workspace_id', filters.workspace_id);
    if (filters?.status) qs.set('status', filters.status);
    if (filters?.scope) qs.set('scope', filters.scope);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    const res = await this.request(
      `/api/v1/admin/connections${suffix}`,
      z.object({
        connections: z
          .array(AdminConnectionSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.connections;
  }

  public createAdminConnection(payload: {
    type: 'api_key' | 'mcp_token';
    workspace_id: string;
    user_id?: string;
    name: string;
    scopes: string[];
    read_only?: boolean;
    expires_at?: string | null;
  }): Promise<CreateConnectionResult> {
    return this.request('/api/v1/admin/connections', CreateConnectionResultSchema, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  public revokeAdminConnection(
    type: 'api_key' | 'mcp_token',
    id: string,
  ): Promise<RevokeConnectionResult> {
    return this.request(
      `/api/v1/admin/connections/${encodeURIComponent(type)}/${encodeURIComponent(id)}/revoke`,
      RevokeConnectionResultSchema,
      { method: 'POST' },
    );
  }

  public getAdminUsabilityAnalytics(params?: {
    from?: string;
    to?: string;
    workspace_id?: string;
  }): Promise<UsabilityAnalytics> {
    const qs = new URLSearchParams();
    if (params?.from) qs.set('from', params.from);
    if (params?.to) qs.set('to', params.to);
    if (params?.workspace_id) qs.set('workspace_id', params.workspace_id);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return this.request(`/api/v1/admin/analytics/usability${suffix}`, UsabilityAnalyticsSchema);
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
