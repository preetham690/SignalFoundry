-- 001_initial.sql
-- SignalFoundry initial schema. All timestamps are stored in UTC (ISO-8601).
PRAGMA foreign_keys = ON;

-- Research scans: top-level research runs.
CREATE TABLE research_scans (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    objective TEXT NOT NULL DEFAULT '',
    repo_queries TEXT NOT NULL DEFAULT '[]',
    issue_queries TEXT NOT NULL DEFAULT '[]',
    language_filter TEXT NOT NULL DEFAULT '',
    min_stars INTEGER NOT NULL DEFAULT 0,
    max_repo_age_days INTEGER NOT NULL DEFAULT 0, -- 0 = no limit
    max_repositories INTEGER NOT NULL DEFAULT 30,
    max_issues_per_repo INTEGER NOT NULL DEFAULT 15,
    max_comments_per_issue INTEGER NOT NULL DEFAULT 10,
    max_search_pages INTEGER NOT NULL DEFAULT 5,
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued','running','completed','failed','cancelled')),
    progress_json TEXT NOT NULL DEFAULT '{}',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    started_at TEXT,
    completed_at TEXT
);

CREATE TABLE repositories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    github_id INTEGER NOT NULL,
    full_name TEXT NOT NULL,
    url TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    language TEXT NOT NULL DEFAULT '',
    stars INTEGER NOT NULL DEFAULT 0,
    forks INTEGER NOT NULL DEFAULT 0,
    open_issues INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    default_branch TEXT NOT NULL DEFAULT '',
    license_spdx TEXT NOT NULL DEFAULT '',
    license_name TEXT NOT NULL DEFAULT '',
    readme TEXT NOT NULL DEFAULT '',
    readme_fetched INTEGER NOT NULL DEFAULT 0,
    fetch_error TEXT NOT NULL DEFAULT '',
    discovered_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (scan_id, github_id)
);
CREATE INDEX idx_repositories_scan ON repositories(scan_id);
CREATE INDEX idx_repositories_github ON repositories(github_id);

CREATE TABLE issues (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    repository_id INTEGER NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    github_id INTEGER NOT NULL,
    number INTEGER NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL,
    labels TEXT NOT NULL DEFAULT '[]',
    state TEXT NOT NULL,
    author_login TEXT NOT NULL DEFAULT '',
    is_pull_request INTEGER NOT NULL DEFAULT 0,
    comments_count INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    fetch_error TEXT NOT NULL DEFAULT '',
    discovered_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (repository_id, number)
);
CREATE INDEX idx_issues_scan ON issues(scan_id);

CREATE TABLE issue_comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    issue_id INTEGER NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    github_id INTEGER NOT NULL,
    author_login TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT '',
    fetched_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (issue_id, github_id)
);
CREATE INDEX idx_issue_comments_issue ON issue_comments(issue_id);

-- Normalized evidence records. Unique per (scan, source URL) so an issue
-- that surfaces in several search queries is never counted twice.
CREATE TABLE evidence (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    repository_id INTEGER REFERENCES repositories(id) ON DELETE SET NULL,
    issue_id INTEGER REFERENCES issues(id) ON DELETE SET NULL,
    source_type TEXT NOT NULL,
    source_url TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    engagement INTEGER NOT NULL DEFAULT 0,
    extracted_problem TEXT NOT NULL DEFAULT '',
    classification TEXT NOT NULL DEFAULT 'other',
    confidence REAL NOT NULL DEFAULT 0.5,
    source_created_at TEXT NOT NULL,
    source_updated_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (scan_id, source_url)
);
CREATE INDEX idx_evidence_scan ON evidence(scan_id);
CREATE INDEX idx_evidence_repo ON evidence(repository_id);
CREATE INDEX idx_evidence_class ON evidence(classification);
CREATE INDEX idx_evidence_created ON evidence(created_at);

CREATE TABLE problem_clusters (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    evidence_count INTEGER NOT NULL DEFAULT 0,
    raw_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_clusters_scan ON problem_clusters(scan_id);

CREATE TABLE opportunities (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    problem_statement TEXT NOT NULL DEFAULT '',
    target_users TEXT NOT NULL DEFAULT '[]',
    problem_frequency TEXT NOT NULL DEFAULT '',
    current_workarounds TEXT NOT NULL DEFAULT '[]',
    existing_solutions TEXT NOT NULL DEFAULT '[]',
    identified_gap TEXT NOT NULL DEFAULT '',
    proposed_product TEXT NOT NULL DEFAULT '',
    differentiation TEXT NOT NULL DEFAULT '',
    open_source_foundation TEXT NOT NULL DEFAULT '[]',
    evidence_ids TEXT NOT NULL DEFAULT '[]',
    risks TEXT NOT NULL DEFAULT '[]',
    assumptions TEXT NOT NULL DEFAULT '[]',
    confidence REAL NOT NULL DEFAULT 0,
    score_total INTEGER NOT NULL DEFAULT 0,
    score_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'new'
        CHECK (status IN ('new','investigating','shortlisted','rejected','validated','building')),
    notes TEXT NOT NULL DEFAULT '',
    cluster_id INTEGER REFERENCES problem_clusters(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_opportunities_status ON opportunities(status);
CREATE INDEX idx_opportunities_score ON opportunities(score_total);
CREATE INDEX idx_opportunities_updated ON opportunities(updated_at);

-- Transparent scoring: one row per dimension, each with an explanation.
CREATE TABLE opportunity_scores (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    opportunity_id INTEGER NOT NULL REFERENCES opportunities(id) ON DELETE CASCADE,
    dimension TEXT NOT NULL
        CHECK (dimension IN ('evidence_strength','problem_severity','frequency_recurrence','differentiation','feasibility')),
    score INTEGER NOT NULL,
    explanation TEXT NOT NULL DEFAULT '',
    is_manual INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE (opportunity_id, dimension)
);
CREATE INDEX idx_opportunity_scores_opp ON opportunity_scores(opportunity_id);

-- One opportunity can belong to one or more research scans.
CREATE TABLE opportunity_scan (
    opportunity_id INTEGER NOT NULL REFERENCES opportunities(id) ON DELETE CASCADE,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    PRIMARY KEY (opportunity_id, scan_id)
);
CREATE INDEX idx_opp_scan_scan ON opportunity_scan(scan_id);

CREATE TABLE opportunity_evidence (
    opportunity_id INTEGER NOT NULL REFERENCES opportunities(id) ON DELETE CASCADE,
    evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
    PRIMARY KEY (opportunity_id, evidence_id)
);
CREATE INDEX idx_opp_evidence_ev ON opportunity_evidence(evidence_id);

CREATE TABLE opportunity_notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    opportunity_id INTEGER NOT NULL REFERENCES opportunities(id) ON DELETE CASCADE,
    body TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_opp_notes_opp ON opportunity_notes(opportunity_id);

-- Persisted background job records so restarting the backend never erases
-- in-flight or completed research.
CREATE TABLE jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued','running','completed','failed','cancelled')),
    progress_json TEXT NOT NULL DEFAULT '{}',
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    started_at TEXT,
    finished_at TEXT
);
CREATE INDEX idx_jobs_scan ON jobs(scan_id);
CREATE INDEX idx_jobs_status ON jobs(status);

CREATE TABLE llm_analysis_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
    stage TEXT NOT NULL,
    provider TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT '',
    prompt TEXT NOT NULL DEFAULT '',
    response TEXT NOT NULL DEFAULT '',
    parsed_json TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'completed'
        CHECK (status IN ('running','completed','failed')),
    error TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL DEFAULT (datetime('now')),
    finished_at TEXT
);
CREATE INDEX idx_llm_runs_scan ON llm_analysis_runs(scan_id);

CREATE INDEX idx_issues_repo ON issues(repository_id);