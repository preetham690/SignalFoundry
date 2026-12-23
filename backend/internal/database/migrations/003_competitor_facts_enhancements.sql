-- Migration 003: Enhance competitor_facts for evidence-backed competitor research
-- Adds verification state, research completion timestamp, and support for explicit no-competitor findings.

-- Add verification_state column to track fact verification status
ALTER TABLE competitor_facts ADD COLUMN verification_state TEXT NOT NULL DEFAULT 'unverified'
    CHECK (verification_state IN ('unverified', 'verified', 'no_relevant_competitor'));

-- Add research_completed_at timestamp to track when competitor research was actually performed
ALTER TABLE competitor_facts ADD COLUMN research_completed_at TEXT;

-- Add index for verification state queries
CREATE INDEX IF NOT EXISTS idx_comp_verification ON competitor_facts(verification_state);

-- Add index for research completion queries
CREATE INDEX IF NOT EXISTS idx_comp_research_completed ON competitor_facts(research_completed_at);

-- Note: product_name can be NULL/empty when verification_state = 'no_relevant_competitor'
-- This represents an explicit completed research finding that no relevant competitor exists.