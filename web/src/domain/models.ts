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
