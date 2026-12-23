import { z } from 'zod';

export const AccessLevelSchema = z.enum(['Leitura', 'Leitura e Edição']);
export type AccessLevel = z.infer<typeof AccessLevelSchema>;

export const UserSchema = z.object({
  id: z.string(),
  email: z.string().email(),
  name: z.string(),
  email_verified: z.boolean().optional().default(false),
  is_active: z.boolean().optional().default(true),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type User = z.infer<typeof UserSchema>;

export const WorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  is_personal: z.boolean().optional().default(false),
  owner_user_id: z.string(),
  role: z.string().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type Workspace = z.infer<typeof WorkspaceSchema>;

export const SessionResponseSchema = z.object({
  user: UserSchema,
  workspace: WorkspaceSchema.nullable().optional(),
  expires_at: z.string().optional(),
});
export type SessionResponse = z.infer<typeof SessionResponseSchema>;

export const CollectionSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  name: z.string(),
  description: z.string().optional().default(''),
  created_by_user_id: z.string().optional(),
  effective_access: z.string().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type Collection = z.infer<typeof CollectionSchema>;

export const NotebookSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  collection_id: z.string(),
  name: z.string(),
  description: z.string().optional().default(''),
  created_by_user_id: z.string().optional(),
  effective_access: z.string().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type Notebook = z.infer<typeof NotebookSchema>;

export const DocumentSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  notebook_id: z.string(),
  title: z.string(),
  origin: z.string().optional().default('manual'),
  categories: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
  tags: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
  current_version: z.number().int(),
  content: z.string().optional().default(''),
  content_format: z.string().optional().default('markdown'),
  author_user_id: z.string().optional().default(''),
  effective_access: z.string().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type DocumentItem = z.infer<typeof DocumentSchema>;

export const DocumentVersionSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  document_id: z.string(),
  version_number: z.number().int(),
  title: z.string(),
  content: z.string(),
  content_format: z.string().optional().default('markdown'),
  origin: z.string().optional().default('manual'),
  author_user_id: z.string().optional().default(''),
  created_at: z.string(),
});
export type DocumentVersion = z.infer<typeof DocumentVersionSchema>;

export function canEditResource(effectiveAccess?: string): boolean {
  return effectiveAccess === 'Leitura e Edição';
}

export const ImportJobStatusSchema = z.enum(['pendente', 'processando', 'concluído', 'erro']);
export type ImportJobStatus = z.infer<typeof ImportJobStatusSchema>;

export const ImportJobSchema = z.object({
  id: z.string(),
  batch_id: z.string().optional(),
  filename: z.string(),
  extension: z.string().optional().default(''),
  size_bytes: z.number().optional().default(0),
  status: z.string(),
  error_message: z.string().nullable().optional().default(''),
  attempts: z.number().int().optional().default(0),
  document_id: z.string().nullable().optional(),
  updated_at: z.string().optional().default(''),
});
export type ImportJob = z.infer<typeof ImportJobSchema>;

export const ImportBatchSchema = z.object({
  id: z.string(),
  workspace_id: z.string().optional(),
  notebook_id: z.string().optional(),
  status: z.string(),
  total_items: z.number().int().optional().default(0),
  created_at: z.string().optional().default(''),
  jobs: z
    .array(ImportJobSchema)
    .nullable()
    .optional()
    .transform((v) => v ?? []),
});
export type ImportBatch = z.infer<typeof ImportBatchSchema>;

export const ImportBatchDetailSchema = z.object({
  batch: ImportBatchSchema,
  jobs: z
    .array(ImportJobSchema)
    .nullable()
    .optional()
    .transform((v) => v ?? []),
});
export type ImportBatchDetail = z.infer<typeof ImportBatchDetailSchema>;

export const DocumentRelationSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  source_document_id: z.string(),
  target_document_id: z.string(),
  relation_type: z.string(),
  related_document_id: z.string(),
  related_title: z.string(),
  related_notebook_id: z.string(),
  created_by_user_id: z.string().optional().default(''),
  created_at: z.string().optional().default(''),
});
export type DocumentRelation = z.infer<typeof DocumentRelationSchema>;

export const DiffLineSchema = z.object({
  type: z.enum(['context', 'added', 'removed']),
  line_number_from: z.number().int().nullable().optional(),
  line_number_to: z.number().int().nullable().optional(),
  content: z.string(),
});
export type DiffLine = z.infer<typeof DiffLineSchema>;

export const DocumentDiffSchema = z.object({
  document_id: z.string(),
  from_version: z.number().int(),
  to_version: z.number().int(),
  from_title: z.string(),
  to_title: z.string(),
  title_changed: z.boolean(),
  summary: z.object({
    added: z.number().int(),
    removed: z.number().int(),
    unchanged: z.number().int(),
  }),
  lines: z
    .array(DiffLineSchema)
    .nullable()
    .transform((v) => v ?? []),
});
export type DocumentDiff = z.infer<typeof DocumentDiffSchema>;

export const RestoreDocumentResultSchema = z.object({
  document: DocumentSchema,
  restored_from_version: z.number().int(),
});
export type RestoreDocumentResult = z.infer<typeof RestoreDocumentResultSchema>;

export const MoveDocumentsResultSchema = z.object({
  target_notebook_id: z.string(),
  moved_count: z.number().int(),
  documents: z
    .array(DocumentSchema)
    .nullable()
    .transform((v) => v ?? []),
});
export type MoveDocumentsResult = z.infer<typeof MoveDocumentsResultSchema>;

export const SearchModeSchema = z.enum(['hybrid', 'textual', 'semantic', 'metadata']);
export type SearchMode = z.infer<typeof SearchModeSchema>;

export const SearchHitSchema = z.object({
  document_id: z.string(),
  workspace_id: z.string(),
  notebook_id: z.string(),
  title: z.string(),
  origin: z.string(),
  current_version: z.number().int(),
  score: z.number(),
  fts_rank: z.number().int().nullable().optional(),
  semantic_rank: z.number().int().nullable().optional(),
  snippet: z.string().optional().default(''),
  tags: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
  updated_at: z.string(),
});
export type SearchHit = z.infer<typeof SearchHitSchema>;

export const SearchResponseSchema = z.object({
  mode: SearchModeSchema,
  query: z.string(),
  total: z.number().int(),
  took_ms: z.number(),
  items: z
    .array(SearchHitSchema)
    .nullable()
    .transform((v) => v ?? []),
});
export type SearchResponse = z.infer<typeof SearchResponseSchema>;

export function isWorkspaceAdmin(workspace?: Pick<Workspace, 'role'> | null): boolean {
  return workspace?.role === 'Administrador';
}

export const APIKeySchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  created_by_user_id: z.string().optional().default(''),
  name: z.string(),
  key_prefix: z.string(),
  scopes: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
  read_only: z.boolean().optional().default(false),
  expires_at: z.string().nullable().optional(),
  revoked_at: z.string().nullable().optional(),
  last_used_at: z.string().nullable().optional(),
  created_at: z.string(),
});
export type APIKey = z.infer<typeof APIKeySchema>;

export const APIKeyCreatedSchema = z.object({
  api_key: APIKeySchema,
  secret: z.string(),
});
export type APIKeyCreated = z.infer<typeof APIKeyCreatedSchema>;

export const MCPTokenScopesSchema = z.object({
  collection_ids: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
  notebook_ids: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
});
export type MCPTokenScopes = z.infer<typeof MCPTokenScopesSchema>;

export const MCPTokenSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  user_id: z.string(),
  name: z.string(),
  token_prefix: z.string(),
  scopes: MCPTokenScopesSchema,
  read_only: z.boolean().optional().default(true),
  expires_at: z.string().nullable().optional(),
  revoked_at: z.string().nullable().optional(),
  last_used_at: z.string().nullable().optional(),
  created_at: z.string(),
});
export type MCPToken = z.infer<typeof MCPTokenSchema>;

export const MCPTokenCreatedSchema = z.object({
  mcp_token: MCPTokenSchema,
  secret: z.string(),
});
export type MCPTokenCreated = z.infer<typeof MCPTokenCreatedSchema>;

export const WorkspaceQuotaSchema = z.object({
  workspace_id: z.string(),
  storage_used_bytes: z.number(),
  storage_limit_bytes: z.number(),
  documents_count: z.number().int(),
  documents_limit: z.number().int(),
  storage_percent: z.number(),
  documents_percent: z.number(),
  alert_80: z.boolean(),
  blocked_100: z.boolean(),
});
export type WorkspaceQuota = z.infer<typeof WorkspaceQuotaSchema>;

export const OpsServiceStatusSchema = z.object({
  name: z.string(),
  status: z.string(),
  latency_ms: z.number().optional().default(0),
  requests_total: z.number().int().optional().default(0),
  errors_total: z.number().int().optional().default(0),
});
export type OpsServiceStatus = z.infer<typeof OpsServiceStatusSchema>;

export const OpsQueueStatusSchema = z.object({
  name: z.string(),
  messages: z.number().int().optional().default(0),
  consumers: z.number().int().optional().default(0),
  dlq: z.boolean().optional().default(false),
});
export type OpsQueueStatus = z.infer<typeof OpsQueueStatusSchema>;

export const OpsOverviewSchema = z.object({
  services: z
    .array(OpsServiceStatusSchema)
    .nullable()
    .transform((v) => v ?? []),
  queues: z
    .array(OpsQueueStatusSchema)
    .nullable()
    .transform((v) => v ?? []),
  generated_at: z.string(),
});
export type OpsOverview = z.infer<typeof OpsOverviewSchema>;

export const DLQMessageSchema = z.object({
  message_id: z.string().optional().default(''),
  routing_key: z.string().optional().default(''),
  payload_preview: z.string().optional().default(''),
  error_reason: z.string().optional().default(''),
  redelivered: z.boolean().optional().default(false),
});
export type DLQMessage = z.infer<typeof DLQMessageSchema>;

export const DLQInspectResponseSchema = z.object({
  queue: z.string(),
  messages: z
    .array(DLQMessageSchema)
    .nullable()
    .transform((v) => v ?? []),
});
export type DLQInspectResponse = z.infer<typeof DLQInspectResponseSchema>;

export const DLQReprocessResultSchema = z.object({
  queue: z.string(),
  reprocessed_count: z.number().int(),
});
export type DLQReprocessResult = z.infer<typeof DLQReprocessResultSchema>;
