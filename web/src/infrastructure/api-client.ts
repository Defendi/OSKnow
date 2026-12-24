import {
  type APIKey,
  type APIKeyCreated,
  APIKeyCreatedSchema,
  APIKeySchema,
  type AdminConnection,
  AdminConnectionSchema,
  type AdminImportListResponse,
  AdminImportListResponseSchema,
  type AdminQuotaItem,
  AdminQuotaItemSchema,
  type AdminUser,
  type AdminUserList,
  AdminUserListSchema,
  AdminUserSchema,
  type AdminWebhook,
  AdminWebhookSchema,
  type AdminWorkspace,
  type AdminWorkspaceMember,
  AdminWorkspaceMemberSchema,
  AdminWorkspaceSchema,
  type AuthProviders,
  AuthProvidersSchema,
  type CancelAdminImportResult,
  CancelAdminImportResultSchema,
  type Collection,
  CollectionSchema,
  type CreateConnectionResult,
  CreateConnectionResultSchema,
  type CreateShareLinkResult,
  CreateShareLinkResultSchema,
  type CreateWebhookResult,
  CreateWebhookResultSchema,
  type DLQInspectResponse,
  DLQInspectResponseSchema,
  type DLQReprocessResult,
  DLQReprocessResultSchema,
  type DeleteAdminImportResult,
  DeleteAdminImportResultSchema,
  type DocumentAttachment,
  DocumentAttachmentSchema,
  type DocumentBacklinksResult,
  DocumentBacklinksResultSchema,
  type DocumentDiff,
  DocumentDiffSchema,
  type DocumentItem,
  type DocumentRelation,
  DocumentRelationSchema,
  DocumentSchema,
  type DocumentURLSchedule,
  DocumentURLScheduleSchema,
  type DocumentVersion,
  DocumentVersionSchema,
  type ExportDocumentsInput,
  type ExportDownloadResult,
  type FavoriteDocument,
  FavoriteDocumentSchema,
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
  type NoteTemplate,
  NoteTemplateSchema,
  type Notebook,
  NotebookSchema,
  type OpsOverview,
  OpsOverviewSchema,
  type PublicConfig,
  PublicConfigSchema,
  type PublicSharedDocument,
  PublicSharedDocumentSchema,
  type RecaptureInterval,
  type RecentDocument,
  RecentDocumentSchema,
  type RestoreDocumentResult,
  RestoreDocumentResultSchema,
  type RevokeConnectionResult,
  RevokeConnectionResultSchema,
  type SearchMode,
  type SearchResponse,
  SearchResponseSchema,
  type SessionResponse,
  SessionResponseSchema,
  type ShareLink,
  ShareLinkSchema,
  type TrashListResult,
  TrashListResultSchema,
  type UpdateQuotaResult,
  UpdateQuotaResultSchema,
  type UsabilityAnalytics,
  UsabilityAnalyticsSchema,
  type UserProfile,
  UserProfileSchema,
  type UserWorkspaceMembership,
  UserWorkspaceMembershipSchema,
  type Webhook,
  type WebhookDelivery,
  WebhookDeliverySchema,
  WebhookSchema,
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

  public async listTemplates(workspaceId: string): Promise<NoteTemplate[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/templates`,
      z.object({
        templates: z
          .array(NoteTemplateSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.templates;
  }

  public async createTemplate(
    workspaceId: string,
    payload: { name: string; category?: string; description?: string; content: string },
  ): Promise<NoteTemplate> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/templates`,
      z.object({ template: NoteTemplateSchema }),
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    );
    return res.template;
  }

  public deleteTemplate(workspaceId: string, templateId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/templates/${encodeURIComponent(templateId)}`,
      { method: 'DELETE' },
    );
  }

  public async listDocumentAttachments(
    workspaceId: string,
    documentId: string,
  ): Promise<DocumentAttachment[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/attachments`,
      z.object({
        attachments: z
          .array(DocumentAttachmentSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.attachments;
  }

  public async uploadDocumentAttachment(
    workspaceId: string,
    documentId: string,
    file: File,
  ): Promise<DocumentAttachment> {
    const formData = new FormData();
    formData.append('file', file);
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/attachments`,
      z.object({ attachment: DocumentAttachmentSchema }),
      {
        method: 'POST',
        body: formData,
      },
    );
    return res.attachment;
  }

  public deleteDocumentAttachment(
    workspaceId: string,
    documentId: string,
    attachmentId: string,
  ): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/attachments/${encodeURIComponent(attachmentId)}`,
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

  // --- Produtividade: Favoritos, Recentes, Lixeira e Backlinks (OSK-54) ---

  public async listFavorites(workspaceId: string): Promise<FavoriteDocument[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/favorites`,
      z.object({
        favorites: z
          .array(FavoriteDocumentSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.favorites;
  }

  public addFavorite(workspaceId: string, documentId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/favorite`,
      { method: 'PUT' },
    );
  }

  public removeFavorite(workspaceId: string, documentId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/favorite`,
      { method: 'DELETE' },
    );
  }

  public async listRecents(workspaceId: string, limit = 10): Promise<RecentDocument[]> {
    const qs = new URLSearchParams({ limit: String(limit) });
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/recents?${qs.toString()}`,
      z.object({
        recents: z
          .array(RecentDocumentSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.recents;
  }

  public listTrash(workspaceId: string): Promise<TrashListResult> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/trash`,
      TrashListResultSchema,
    );
  }

  public async restoreTrashDocument(
    workspaceId: string,
    documentId: string,
  ): Promise<DocumentItem> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/trash/${encodeURIComponent(documentId)}/restore`,
      z.object({ document: DocumentSchema }),
      { method: 'POST' },
    );
    return res.document;
  }

  public purgeTrashDocument(workspaceId: string, documentId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/trash/${encodeURIComponent(documentId)}`,
      { method: 'DELETE' },
    );
  }

  public listBacklinks(workspaceId: string, documentId: string): Promise<DocumentBacklinksResult> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/backlinks`,
      DocumentBacklinksResultSchema,
    );
  }

  // --- Portabilidade e Share Links (OSK-55) ---

  public async exportDocuments(
    workspaceId: string,
    payload: ExportDocumentsInput,
  ): Promise<ExportDownloadResult> {
    const response = await this.fetcher(
      `${this.baseUrl}/api/v1/workspaces/${encodeURIComponent(workspaceId)}/exports`,
      {
        method: 'POST',
        credentials: 'include',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify(payload),
      },
    );

    if (!response.ok) {
      let message = `Erro na exportação (${response.status})`;
      try {
        const errBody = (await response.json()) as { error?: string; message?: string };
        if (errBody.error || errBody.message) {
          message = errBody.error ?? errBody.message ?? message;
        }
      } catch {
        // mantém mensagem padrão
      }
      throw new ApiError(response.status, message, mapStatusToCode(response.status));
    }

    const blob = await response.blob();
    const contentType = response.headers.get('Content-Type') ?? 'application/octet-stream';
    const disposition = response.headers.get('Content-Disposition') ?? '';
    const filenameMatch = /filename="?([^"]+)"?/i.exec(disposition);
    const defaultExt =
      payload.format === 'pdf'
        ? 'pdf'
        : payload.format === 'markdown' && contentType.includes('text/markdown')
          ? 'md'
          : 'zip';
    const filename = filenameMatch?.[1]?.trim() || `osknow-export.${defaultExt}`;

    return { blob, filename, contentType };
  }

  public async listShareLinks(workspaceId: string, documentId: string): Promise<ShareLink[]> {
    const res = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/share-links`,
      z.object({
        share_links: z
          .array(ShareLinkSchema)
          .nullable()
          .transform((v) => v ?? []),
      }),
    );
    return res.share_links;
  }

  public createShareLink(
    workspaceId: string,
    documentId: string,
    payload: { label?: string; expires_in_hours?: number; expires_at?: string },
  ): Promise<CreateShareLinkResult> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/share-links`,
      CreateShareLinkResultSchema,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  public revokeShareLink(workspaceId: string, documentId: string, linkId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/share-links/${encodeURIComponent(linkId)}`,
      { method: 'DELETE' },
    );
  }

  public async getPublicSharedDocument(token: string): Promise<PublicSharedDocument> {
    const response = await this.fetcher(
      `${this.baseUrl}/api/v1/public/share/${encodeURIComponent(token)}`,
      {
        method: 'GET',
        headers: { Accept: 'application/json' },
      },
    );

    if (!response.ok) {
      let message = 'Link indisponível, revogado ou expirado.';
      try {
        const errBody = (await response.json()) as { error?: string };
        if (errBody.error) {
          message = errBody.error;
        }
      } catch {
        // mantém mensagem padrão
      }
      throw new ApiError(response.status, message, mapStatusToCode(response.status));
    }

    const raw: unknown = await response.json();
    const parsed = z.object({ document: PublicSharedDocumentSchema }).parse(raw);
    return parsed.document;
  }

  // --- White-Label, Webhooks e Recaptura Periódica (OSK-56) ---

  public async getPublicConfig(): Promise<PublicConfig> {
    const response = await this.fetcher(`${this.baseUrl}/api/v1/config/public`, {
      method: 'GET',
      headers: { Accept: 'application/json' },
    });
    if (!response.ok) {
      throw new ApiError(
        response.status,
        'Falha ao carregar configuração pública',
        mapStatusToCode(response.status),
      );
    }
    const raw: unknown = await response.json();
    return PublicConfigSchema.parse(raw);
  }

  public async listWebhooks(workspaceId: string): Promise<Webhook[]> {
    const data = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/webhooks`,
      z.object({
        webhooks: z
          .array(WebhookSchema)
          .nullable()
          .optional()
          .transform((v) => v ?? []),
      }),
    );
    return data.webhooks;
  }

  public createWebhook(
    workspaceId: string,
    payload: {
      name: string;
      target_url: string;
      events: string[];
      custom_headers?: Record<string, string>;
      secret?: string;
    },
  ): Promise<CreateWebhookResult> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/webhooks`,
      CreateWebhookResultSchema,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  public updateWebhook(
    workspaceId: string,
    webhookId: string,
    payload: {
      name?: string;
      target_url?: string;
      events?: string[];
      custom_headers?: Record<string, string>;
      is_active?: boolean;
      rotate_secret?: boolean;
    },
  ): Promise<{ webhook: Webhook; secret?: string }> {
    return this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/webhooks/${encodeURIComponent(webhookId)}`,
      z.object({ webhook: WebhookSchema, secret: z.string().optional() }),
      {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  public deleteWebhook(workspaceId: string, webhookId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/webhooks/${encodeURIComponent(webhookId)}`,
      { method: 'DELETE' },
    );
  }

  public async testWebhook(workspaceId: string, webhookId: string): Promise<WebhookDelivery> {
    const data = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/webhooks/${encodeURIComponent(webhookId)}/test`,
      z.object({ delivery: WebhookDeliverySchema }),
      { method: 'POST' },
    );
    return data.delivery;
  }

  public async listWebhookDeliveries(
    workspaceId: string,
    webhookId: string,
    limit = 50,
  ): Promise<WebhookDelivery[]> {
    const data = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/webhooks/${encodeURIComponent(webhookId)}/deliveries?limit=${limit}`,
      z.object({
        deliveries: z
          .array(WebhookDeliverySchema)
          .nullable()
          .optional()
          .transform((v) => v ?? []),
      }),
    );
    return data.deliveries;
  }

  public async getDocumentRecaptureSchedule(
    workspaceId: string,
    documentId: string,
  ): Promise<DocumentURLSchedule | null> {
    const data = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/recapture-schedule`,
      z.object({ schedule: DocumentURLScheduleSchema.nullable().optional().default(null) }),
    );
    return data.schedule;
  }

  public async upsertDocumentRecaptureSchedule(
    workspaceId: string,
    documentId: string,
    payload: { interval_unit: RecaptureInterval; is_active: boolean },
  ): Promise<DocumentURLSchedule> {
    const data = await this.request(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/recapture-schedule`,
      z.object({ schedule: DocumentURLScheduleSchema }),
      {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
    return data.schedule;
  }

  public deleteDocumentRecaptureSchedule(workspaceId: string, documentId: string): Promise<void> {
    return this.requestVoid(
      `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(documentId)}/recapture-schedule`,
      { method: 'DELETE' },
    );
  }

  public async listAdminWebhooks(filters?: {
    workspace_id?: string;
    active?: boolean;
  }): Promise<AdminWebhook[]> {
    const params = new URLSearchParams();
    if (filters?.workspace_id) params.set('workspace_id', filters.workspace_id);
    if (filters?.active !== undefined) params.set('active', String(filters.active));
    const qs = params.toString();
    const data = await this.request(
      `/api/v1/admin/webhooks${qs ? `?${qs}` : ''}`,
      z.object({
        webhooks: z
          .array(AdminWebhookSchema)
          .nullable()
          .optional()
          .transform((v) => v ?? []),
      }),
    );
    return data.webhooks;
  }

  public async updateAdminWebhook(
    webhookId: string,
    payload: { name?: string; is_active?: boolean },
  ): Promise<AdminWebhook> {
    const data = await this.request(
      `/api/v1/admin/webhooks/${encodeURIComponent(webhookId)}`,
      z.object({ webhook: AdminWebhookSchema }),
      {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
    return data.webhook;
  }

  public deleteAdminWebhook(webhookId: string): Promise<void> {
    return this.requestVoid(`/api/v1/admin/webhooks/${encodeURIComponent(webhookId)}`, {
      method: 'DELETE',
    });
  }

  public async listAdminWebhookDeliveries(
    webhookId: string,
    limit = 50,
  ): Promise<WebhookDelivery[]> {
    const data = await this.request(
      `/api/v1/admin/webhooks/${encodeURIComponent(webhookId)}/deliveries?limit=${limit}`,
      z.object({
        deliveries: z
          .array(WebhookDeliverySchema)
          .nullable()
          .optional()
          .transform((v) => v ?? []),
      }),
    );
    return data.deliveries;
  }

  public listAdminImports(params?: {
    q?: string;
    status?: string;
    workspace_id?: string;
    limit?: number;
    offset?: number;
  }): Promise<AdminImportListResponse> {
    const qs = new URLSearchParams();
    if (params?.q) qs.set('q', params.q);
    if (params?.status) qs.set('status', params.status);
    if (params?.workspace_id) qs.set('workspace_id', params.workspace_id);
    if (params?.limit !== undefined) qs.set('limit', String(params.limit));
    if (params?.offset !== undefined) qs.set('offset', String(params.offset));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return this.request(`/api/v1/admin/imports${suffix}`, AdminImportListResponseSchema);
  }

  public cancelAdminImport(jobId: string): Promise<CancelAdminImportResult> {
    return this.request(
      `/api/v1/admin/imports/${encodeURIComponent(jobId)}/cancel`,
      CancelAdminImportResultSchema,
      { method: 'POST' },
    );
  }

  public deleteAdminImport(
    jobId: string,
    deleteDocument = false,
  ): Promise<DeleteAdminImportResult> {
    const qs = new URLSearchParams({
      delete_document: deleteDocument ? 'true' : 'false',
    });
    return this.request(
      `/api/v1/admin/imports/${encodeURIComponent(jobId)}?${qs.toString()}`,
      DeleteAdminImportResultSchema,
      { method: 'DELETE' },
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
