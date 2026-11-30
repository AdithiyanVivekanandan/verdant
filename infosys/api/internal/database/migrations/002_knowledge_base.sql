CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

CREATE TABLE IF NOT EXISTS knowledge_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_org TEXT NOT NULL,
    title TEXT NOT NULL,
    license_status TEXT NOT NULL,
    region TEXT NOT NULL DEFAULT 'India',
    url TEXT NOT NULL,
    published_at DATE NULL,
    verified_at TIMESTAMPTZ NULL,
    checksum TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (source_org, url)
);

CREATE TABLE IF NOT EXISTS knowledge_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id UUID NOT NULL REFERENCES knowledge_sources(id) ON DELETE CASCADE,
    record_slug VARCHAR(160) NOT NULL UNIQUE,
    domain TEXT NOT NULL,
    crop TEXT NOT NULL DEFAULT '',
    variety TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT 'India',
    soil_type TEXT NOT NULL DEFAULT '',
    climate TEXT NOT NULL DEFAULT '',
    growth_stage TEXT NOT NULL DEFAULT '',
    confidence_quality TEXT NOT NULL DEFAULT 'reviewed',
    record_json JSONB NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    last_verified_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_knowledge_records_domain_crop
    ON knowledge_records (domain, lower(crop), lower(region));

CREATE TABLE IF NOT EXISTS knowledge_chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    record_id UUID NOT NULL REFERENCES knowledge_records(id) ON DELETE CASCADE,
    chunk_index INTEGER NOT NULL,
    domain TEXT NOT NULL,
    crop TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT 'India',
    soil_type TEXT NOT NULL DEFAULT '',
    growth_stage TEXT NOT NULL DEFAULT '',
    chunk_text TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    content_sha256 CHAR(64) NOT NULL UNIQUE,
    embedding VECTOR(384),
    content_tsv TSVECTOR GENERATED ALWAYS AS (
        to_tsvector(
            'english',
            coalesce(crop, '') || ' ' ||
            coalesce(domain, '') || ' ' ||
            coalesce(region, '') || ' ' ||
            coalesce(soil_type, '') || ' ' ||
            coalesce(growth_stage, '') || ' ' ||
            chunk_text
        )
    ) STORED,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_record
    ON knowledge_chunks (record_id, chunk_index);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_tsv
    ON knowledge_chunks USING GIN (content_tsv);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_trgm
    ON knowledge_chunks USING GIN (chunk_text gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_vec
    ON knowledge_chunks USING hnsw (embedding vector_cosine_ops);

CREATE TABLE IF NOT EXISTS ai_citations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id TEXT NOT NULL,
    user_id UUID NULL,
    record_id UUID NULL REFERENCES knowledge_records(id) ON DELETE SET NULL,
    chunk_id UUID NULL REFERENCES knowledge_chunks(id) ON DELETE SET NULL,
    source_org TEXT NOT NULL,
    title TEXT NOT NULL,
    url TEXT NOT NULL,
    grounding_type TEXT NOT NULL CHECK (grounding_type IN (
        'verified_source',
        'general_knowledge',
        'model_inference',
        'unverified_assumption'
    )),
    relevance_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_citations_request
    ON ai_citations (request_id, created_at DESC);

ALTER TABLE knowledge_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_citations ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'knowledge_sources' AND policyname = 'read_knowledge_sources'
    ) THEN
        CREATE POLICY read_knowledge_sources ON knowledge_sources FOR SELECT TO authenticated USING (active = TRUE);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'knowledge_records' AND policyname = 'read_knowledge_records'
    ) THEN
        CREATE POLICY read_knowledge_records ON knowledge_records FOR SELECT TO authenticated USING (TRUE);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'knowledge_chunks' AND policyname = 'read_knowledge_chunks'
    ) THEN
        CREATE POLICY read_knowledge_chunks ON knowledge_chunks FOR SELECT TO authenticated USING (TRUE);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'ai_citations' AND policyname = 'own_ai_citations'
    ) THEN
        CREATE POLICY own_ai_citations ON ai_citations FOR ALL TO authenticated
            USING (user_id IS NOT NULL AND EXISTS (SELECT 1 FROM profiles p WHERE p.id = user_id AND p.supabase_user_id = auth.uid()));
    END IF;
END $$;
