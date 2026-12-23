-- 002_external_sources.sql
-- Phase 8: External opportunity validation
-- Adds support for non-GitHub evidence sources (Hacker News, Stack Exchange,
-- Reddit) and competitor research tracking.
--
-- Design notes:
--   * `evidence` table already has source_type/source_url columns.
--     We extend it with `document_id` to link to external_documents.
--     Existing GitHub evidence rows are untouched.
--   * Deduplication: external evidence is UNIQUE on (scan_id, source_type,
--     source_url) to prevent double-counting the same URL across queries.
--   * Cross-source correlation is stored in `cross_source_matches`.

-- ---------------------------------------------------------------------------
-- external_documents: raw API responses from non-GitHub providers
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS external_documents (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id       INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    provider      TEXT    NOT NULL,
    source_id     TEXT    NOT NULL,
    url           TEXT    NOT NULL,
    title         TEXT    NOT NULL DEFAULT '',
    content       TEXT    NOT NULL DEFAULT '',
    author        TEXT    NOT NULL DEFAULT '',
    published_at  TEXT    NOT NULL DEFAULT '',
    engagement    INTEGER NOT NULL DEFAULT 0,
    tags          TEXT    NOT NULL DEFAULT '[]',
    raw_json      TEXT    NOT NULL DEFAULT '{}',
    retrieved_at  TEXT    NOT NULL DEFAULT (datetime('now')),
    UNIQUE (scan_id, provider, source_id)
);
CREATE INDEX IF NOT EXISTS idx_ext_docs_scan ON external_documents(scan_id);
CREATE INDEX IF NOT EXISTS idx_ext_docs_prov ON external_documents(provider);

-- ---------------------------------------------------------------------------
-- Extend evidence table: link external evidence to source documents.
-- source_provider values: 'github', 'hackernews', 'stackexchange', 'reddit'
-- source_type values:     'issue', 'hackernews', 'stackexchange', 'reddit'
-- document_id is NULL for GitHub evidence rows.
-- ---------------------------------------------------------------------------
ALTER TABLE evidence ADD COLUMN document_id INTEGER REFERENCES external_documents(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_evidence_doc ON evidence(document_id);
ALTER TABLE evidence ADD COLUMN source_provider TEXT NOT NULL DEFAULT 'github';
CREATE INDEX IF NOT EXISTS idx_evidence_provider ON evidence(source_provider);

-- ---------------------------------------------------------------------------
-- competitor_facts: evidence-linked claims about existing products
-- fact_type: 'verified' | 'user_reported' | 'llm_hypothesis' | 'unverified_assumption'
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS competitor_facts (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    opportunity_id INTEGER NOT NULL REFERENCES opportunities(id) ON DELETE CASCADE,
    product_name   TEXT    NOT NULL,
    claim          TEXT    NOT NULL,
    fact_type      TEXT    NOT NULL DEFAULT 'unverified_assumption'
        CHECK (fact_type IN ('verified','user_reported','llm_hypothesis','unverified_assumption')),
    source_url     TEXT    NOT NULL DEFAULT '',
    source_provider TEXT   NOT NULL DEFAULT '',
    source_title   TEXT    NOT NULL DEFAULT '',
    confidence     REAL    NOT NULL DEFAULT 0.5,
    created_at     TEXT    NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_comp_opp ON competitor_facts(opportunity_id);
CREATE INDEX IF NOT EXISTS idx_comp_type ON competitor_facts(fact_type);

-- ---------------------------------------------------------------------------
-- opportunity_validation: tracks validation pipeline state per opportunity
-- Status values:
--   discovery_only              — only GitHub evidence exists
--   cross_source_corroborated   — external evidence on 2+ independent sources
--   competition_researched      — competitor facts collected
--   customer_validation_pending — customer interviews planned but not done
--   customer_validated          — direct customer research documented
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS opportunity_validation (
    opportunity_id        INTEGER PRIMARY KEY REFERENCES opportunities(id) ON DELETE CASCADE,
    status                TEXT NOT NULL DEFAULT 'discovery_only'
        CHECK (status IN ('discovery_only','cross_source_corroborated',
                          'competition_researched','customer_validation_pending','customer_validated')),
    external_evidence_count INTEGER NOT NULL DEFAULT 0,
    cross_source_confidence REAL    NOT NULL DEFAULT 0.0,
    competitor_researched INTEGER NOT NULL DEFAULT 0,
    customer_research_doc TEXT      NOT NULL DEFAULT '',
    updated_at            TEXT      NOT NULL DEFAULT (datetime('now'))
);

-- ---------------------------------------------------------------------------
-- cross_source_matches: records where a GitHub evidence record and an
-- external evidence record are correlated to the same problem cluster.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS cross_source_matches (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    cluster_id       INTEGER NOT NULL REFERENCES problem_clusters(id) ON DELETE CASCADE,
    github_ev_id     INTEGER NOT NULL REFERENCES evidence(id),
    external_ev_id   INTEGER NOT NULL REFERENCES evidence(id),
    confidence       REAL    NOT NULL DEFAULT 0.5,
    explanation      TEXT    NOT NULL DEFAULT '',
    created_at       TEXT    NOT NULL DEFAULT (datetime('now')),
    UNIQUE (cluster_id, github_ev_id, external_ev_id)
);
CREATE INDEX IF NOT EXISTS idx_xsrc_cluster ON cross_source_matches(cluster_id);

-- ---------------------------------------------------------------------------
-- cluster_evidence: explicit link table between clusters and evidence.
-- The original schema stored evidence_ids in problem_clusters.raw_json;
-- this table provides a proper relational join for cross-source queries.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS cluster_evidence (
    cluster_id INTEGER NOT NULL REFERENCES problem_clusters(id) ON DELETE CASCADE,
    evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
    PRIMARY KEY (cluster_id, evidence_id)
);
CREATE INDEX IF NOT EXISTS idx_ce_evidence ON cluster_evidence(evidence_id);
