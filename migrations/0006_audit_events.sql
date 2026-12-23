-- OSKnow: Trilha de auditoria unificada append-only com política de retenção configurável (Etapa 5 - Maturity)
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

CREATE TABLE IF NOT EXISTS audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('humano', 'sistema', 'agente')),
    actor_id TEXT NOT NULL CHECK (char_length(trim(actor_id)) > 0),
    credential_prefix TEXT,
    resource_type TEXT NOT NULL CHECK (char_length(trim(resource_type)) > 0),
    resource_id TEXT,
    action TEXT NOT NULL CHECK (char_length(trim(action)) > 0),
    outcome TEXT NOT NULL CHECK (outcome IN ('sucesso', 'negado', 'erro')),
    correlation_id TEXT NOT NULL CHECK (char_length(trim(correlation_id)) > 0),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'),
    retain_until TIMESTAMPTZ,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audit_events_workspace_occurred
    ON audit_events (workspace_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_workspace_actor_occurred
    ON audit_events (workspace_id, actor_type, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_workspace_outcome_occurred
    ON audit_events (workspace_id, outcome, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_correlation_id
    ON audit_events (correlation_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_retain_until
    ON audit_events (retain_until)
    WHERE retain_until IS NOT NULL;

CREATE OR REPLACE FUNCTION prevent_audit_event_update()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only: UPDATE operation is not allowed';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_events_append_only ON audit_events;
CREATE TRIGGER trg_audit_events_append_only
    BEFORE UPDATE ON audit_events
    FOR EACH ROW
    EXECUTE FUNCTION prevent_audit_event_update();
