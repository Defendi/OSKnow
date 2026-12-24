import { z } from 'zod';

export const AccessLevelSchema = z.enum(['Leitura', 'Leitura e Edição']);
export type AccessLevel = z.infer<typeof AccessLevelSchema>;

export const UserSchema = z.object({
  id: z.string(),
  email: z.string().email(),
  name: z.string(),
  auth_provider: z.enum(['local', 'google', 'lldap']).optional(),
  platform_role: z.enum(['admin', 'user']).optional(),
  email_verified: z.boolean().optional().default(false),
  is_active: z.boolean().optional().default(true),
  avatar_url: z.string().optional(),
  contact_email: z.string().optional(),
  job_title: z.string().optional(),
  bio: z.string().optional(),
  last_login_at: z.string().nullable().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type User = z.infer<typeof UserSchema>;

export const UserProfileSchema = UserSchema.extend({
  can_change_password: z.boolean().optional().default(false),
});
export type UserProfile = z.infer<typeof UserProfileSchema>;

export const AuthProvidersSchema = z.object({
  google: z.boolean().optional().default(true),
  lldap: z.boolean().optional().default(false),
  local: z.boolean().optional().default(true),
});
export type AuthProviders = z.infer<typeof AuthProvidersSchema>;

export const WorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  description: z.string().optional(),
  status: z.enum(['active', 'suspended']).optional(),
  max_documents: z.number().int().optional(),
  documents_count: z.number().int().optional(),
  is_personal: z.boolean().optional().default(false),
  owner_user_id: z.string(),
  role: z.string().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
export type Workspace = z.infer<typeof WorkspaceSchema>;

export function isPlatformAdmin(user?: Pick<User, 'platform_role'> | null): boolean {
  return user?.platform_role === 'admin';
}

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
  workspace_status: z.enum(['active', 'suspended']).optional().default('active'),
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

// --- Painel Administrativo (OSK-51) ---

export const AdminUserSchema = z.object({
  id: z.string(),
  name: z.string(),
  email: z.string(),
  auth_provider: z.string(),
  platform_role: z.enum(['admin', 'user']),
  is_active: z.boolean(),
  workspaces_count: z.number().int().default(0),
  last_login_at: z.string().nullable().optional(),
  created_at: z.string(),
});
export type AdminUser = z.infer<typeof AdminUserSchema>;

export const AdminUserListSchema = z.object({
  users: z
    .array(AdminUserSchema)
    .nullable()
    .transform((v) => v ?? []),
  total: z.number().int(),
});
export type AdminUserList = z.infer<typeof AdminUserListSchema>;

export const UserWorkspaceMembershipSchema = z.object({
  workspace_id: z.string(),
  workspace_name: z.string(),
  workspace_slug: z.string().optional().default(''),
  role: z.string(),
  created_at: z.string().optional().default(''),
});
export type UserWorkspaceMembership = z.infer<typeof UserWorkspaceMembershipSchema>;

export const AdminQuotaItemSchema = z.object({
  workspace_id: z.string(),
  workspace_name: z.string(),
  workspace_slug: z.string().optional().default(''),
  status: z.enum(['active', 'suspended']).optional().default('active'),
  documents_count: z.number().int(),
  max_documents: z.number().int(),
  documents_percent: z.number(),
  storage_used_bytes: z.number(),
  storage_limit_bytes: z.number(),
  health_status: z.enum(['normal', 'warning', 'blocked']),
});
export type AdminQuotaItem = z.infer<typeof AdminQuotaItemSchema>;

export const UpdateQuotaResultSchema = z.object({
  quota: AdminQuotaItemSchema,
  warning: z.string().nullable().optional(),
});
export type UpdateQuotaResult = z.infer<typeof UpdateQuotaResultSchema>;

export const AdminWorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  description: z.string().optional().default(''),
  status: z.enum(['active', 'suspended']).default('active'),
  owner_user_id: z.string(),
  members_count: z.number().int().default(0),
  documents_count: z.number().int().default(0),
  max_documents: z.number().int().default(100),
  created_at: z.string(),
});
export type AdminWorkspace = z.infer<typeof AdminWorkspaceSchema>;

export const WorkspaceImpactSchema = z.object({
  workspace_id: z.string(),
  workspace_name: z.string(),
  documents_count: z.number().int(),
  members_count: z.number().int(),
  active_api_keys_count: z.number().int(),
  active_mcp_tokens_count: z.number().int(),
});
export type WorkspaceImpact = z.infer<typeof WorkspaceImpactSchema>;

export const WorkspaceMemberSchema = z.object({
  id: z.string().optional().default(''),
  workspace_id: z.string().optional().default(''),
  user_id: z.string(),
  email: z.string().optional().default(''),
  name: z.string().optional().default(''),
  role: z.string(),
  created_at: z.string().optional().default(''),
  updated_at: z.string().optional().default(''),
});
export type WorkspaceMember = z.infer<typeof WorkspaceMemberSchema>;

export const AdminWorkspaceMemberSchema = z.object({
  user_id: z.string(),
  name: z.string().optional().default(''),
  email: z.string(),
  role: z.string(),
  created_at: z.string().optional().default(''),
});
export type AdminWorkspaceMember = z.infer<typeof AdminWorkspaceMemberSchema>;

export const AdminConnectionSchema = z.object({
  id: z.string(),
  type: z.enum(['api_key', 'mcp_token']),
  name: z.string(),
  prefix_masked: z.string(),
  workspace_id: z.string(),
  workspace_name: z.string().optional().default(''),
  scopes: z
    .array(z.string())
    .nullable()
    .optional()
    .transform((v) => v ?? []),
  read_only: z.boolean().optional().default(false),
  creator_email: z.string().optional().default(''),
  created_at: z.string(),
  last_used_at: z.string().nullable().optional(),
  expires_at: z.string().nullable().optional(),
  revoked_at: z.string().nullable().optional(),
  status: z.enum(['active', 'revoked', 'expired']),
});
export type AdminConnection = z.infer<typeof AdminConnectionSchema>;

export const CreateConnectionResultSchema = z.object({
  connection: AdminConnectionSchema,
  secret: z.string(),
});
export type CreateConnectionResult = z.infer<typeof CreateConnectionResultSchema>;

export const RevokeConnectionResultSchema = z.object({
  id: z.string(),
  type: z.string(),
  status: z.string(),
  revoked_at: z.string(),
});
export type RevokeConnectionResult = z.infer<typeof RevokeConnectionResultSchema>;

export const UsabilityAnalyticsSchema = z.object({
  from: z.string(),
  to: z.string(),
  workspace_id: z.string().nullable().optional(),
  summary: z.object({
    documents_created: z.number().int(),
    documents_ingested: z.number().int(),
    searches: z.number().int(),
    rest_calls: z.number().int(),
    mcp_calls: z.number().int(),
    active_users: z.number().int(),
  }),
  series: z.object({
    documents_daily: z
      .array(z.object({ date: z.string(), created: z.number().int(), ingested: z.number().int() }))
      .nullable()
      .transform((v) => v ?? []),
    searches_daily: z
      .array(z.object({ date: z.string(), count: z.number().int() }))
      .nullable()
      .transform((v) => v ?? []),
    integrations_daily: z
      .array(
        z.object({
          date: z.string(),
          rest_calls: z.number().int(),
          mcp_calls: z.number().int(),
        }),
      )
      .nullable()
      .transform((v) => v ?? []),
    active_users_daily: z
      .array(z.object({ date: z.string(), active_users: z.number().int() }))
      .nullable()
      .transform((v) => v ?? []),
  }),
  workspace_ranking: z
    .array(
      z.object({
        workspace_id: z.string(),
        workspace_name: z.string(),
        documents_count: z.number().int(),
        max_documents: z.number().int(),
        searches_count: z.number().int(),
        rest_calls: z.number().int(),
        mcp_calls: z.number().int(),
      }),
    )
    .nullable()
    .transform((v) => v ?? []),
});
export type UsabilityAnalytics = z.infer<typeof UsabilityAnalyticsSchema>;
