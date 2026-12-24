-- OSKnow: OSK-63 - Suporte ao status 'cancelado' em import_jobs e import_batches

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'import_jobs_status_check'
          AND conrelid = 'import_jobs'::regclass
    ) THEN
        ALTER TABLE import_jobs DROP CONSTRAINT import_jobs_status_check;
    END IF;
END $$;

ALTER TABLE import_jobs
    ADD CONSTRAINT import_jobs_status_check
    CHECK (status IN ('pendente', 'processando', 'concluído', 'erro', 'cancelado'));

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'import_batches_status_check'
          AND conrelid = 'import_batches'::regclass
    ) THEN
        ALTER TABLE import_batches DROP CONSTRAINT import_batches_status_check;
    END IF;
END $$;

ALTER TABLE import_batches
    ADD CONSTRAINT import_batches_status_check
    CHECK (status IN ('pendente', 'processando', 'concluído', 'concluído_com_erros', 'erro', 'cancelado'));

CREATE INDEX IF NOT EXISTS idx_import_jobs_created_at_desc
    ON import_jobs (created_at DESC);
