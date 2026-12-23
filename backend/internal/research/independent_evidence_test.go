// Package research: independent_evidence_test.go
// Step 1.1: independent evidence verification.
// Evidence must not count as independent merely because it has a different
// URL when it refers to the same underlying discussion or duplicated
// content; missing author/document metadata must never establish
// independence; and legitimate cross-provider corroboration with positive
// evidence of independence must be preserved.
package research

import (
	"context"
	"database/sql"
	"testing"
)

// insertExternalEvidenceWithContent is like insertExternalEvidence but allows
// the content to vary per record (needed for duplicate-content tests).
func insertExternalEvidenceWithContent(t *testing.T, db *validationTestDB, scanID int64, url, author, provider string, docID *int64, classification, content string) int64 {
	t.Helper()

	var docIDArg any
	if docID != nil {
		docIDArg = *docID
	}

	res, err := db.Exec(`
		INSERT INTO evidence (scan_id, source_type, source_url, title, content, author,
			engagement, extracted_problem, classification, confidence, source_created_at,
			source_updated_at, document_id, source_provider)
		VALUES (?, 'external', ?, 'Test', ?, ?, 1, 'test', ?, 0.5, '2023-01-01', '2023-01-01', ?, ?)`,
		scanID, url, content, author, classification, docIDArg, provider)
	if err != nil {
		t.Fatalf("insert external evidence with content: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

// --- isDuplicateContent unit tests ---

// TestIsDuplicateContent_Identical verifies that identical content is treated
// as a near-duplicate (Jaccard 1.0 >= 0.70).
func TestIsDuplicateContent_Identical(t *testing.T) {
	a := "database connection pool times out under concurrent load in production"
	if !isDuplicateContent(a, a) {
		t.Error("identical content must be treated as a near-duplicate")
	}
}

// TestIsDuplicateContent_EmptyContent pins the empty-content behaviour: with no
// content on one or both sides no duplication judgment is possible, and the
// result is always false (never treated as duplication, and never as
// independence by this helper).
func TestIsDuplicateContent_EmptyContent(t *testing.T) {
	if isDuplicateContent("", "") {
		t.Error("two empty contents must not be treated as a near-duplicate")
	}
	if isDuplicateContent("", "some meaningful content here") {
		t.Error("empty vs non-empty content must not be treated as a near-duplicate")
	}
	if isDuplicateContent("   \t ", "some meaningful content here") {
		t.Error("whitespace-only vs non-empty content must not be treated as a near-duplicate")
	}
	if isDuplicateContent("db", "db") {
		// "db" is a 2-character token and is dropped by tokenizeForJaccard
		// (minimum token length is 3), so no judgment is possible.
		t.Error("content with no significant tokens must not be treated as a near-duplicate")
	}
}

// TestIsDuplicateContent_ShortContent pins the coarse behaviour on very short
// content: identical short contents are duplicates, clearly different short
// contents are not.
func TestIsDuplicateContent_ShortContent(t *testing.T) {
	if !isDuplicateContent("slow db", "slow db") {
		t.Error("identical short content must be treated as a near-duplicate")
	}
	if isDuplicateContent("slow db", "timeout on queue") {
		t.Error("clearly different short content must not be treated as a near-duplicate")
	}
}

// TestIsDuplicateContent_ThresholdBoundary straddles the 0.70 threshold using
// word-level Jaccard over 10 significant tokens:
//   - "below": 5 shared / 15 union tokens -> Jaccard ~0.333 (< 0.70)
//   - "atOrAbove": 8 shared / 11 union tokens -> Jaccard ~0.727 (>= 0.70)
func TestIsDuplicateContent_ThresholdBoundary(t *testing.T) {
	base := "word01 word02 word03 word04 word05 word06 word07 word08 word09 word10"
	below := "word01 word02 word03 word04 word05 word11 word12 word13 word14 word15"
	atOrAbove := "word01 word02 word03 word04 word05 word06 word07 word08 word11"

	if jaccardSimilarity(base, below) >= duplicateContentJaccardThreshold {
		t.Fatalf("test setup error: 'below' pair has Jaccard %v, want < 0.70", jaccardSimilarity(base, below))
	}
	if isDuplicateContent(base, below) {
		t.Error("pair with Jaccard ~0.33 (below 0.70) must NOT be treated as a near-duplicate")
	}
	if jaccardSimilarity(base, atOrAbove) < duplicateContentJaccardThreshold {
		t.Fatalf("test setup error: 'atOrAbove' pair has Jaccard %v, want >= 0.70", jaccardSimilarity(base, atOrAbove))
	}
	if !isDuplicateContent(base, atOrAbove) {
		t.Error("pair with Jaccard ~0.73 (at/above 0.70) must be treated as a near-duplicate")
	}
}

// --- areIndependent unit tests (no database) ---

// TestAreIndependent_DuplicateContentAcrossProviders verifies that near-
// duplicated content is NOT independent even when URLs, document_ids, authors,
// and providers all differ (cross-posted discussion).
func TestAreIndependent_DuplicateContentAcrossProviders(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	// Near-identical content (Jaccard 0.8 >= 0.70): the same discussion
	// cross-posted, with only "production" vs "staging" differing.
	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "user_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
		content: "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "user_b",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
		content: "database connection pool times out under concurrent load in staging",
	}
	if r.areIndependent(a, b) {
		t.Error("near-duplicate content must not count as independent, even across different providers")
	}
}

// TestAreIndependent_DistinctContentCrossProvider verifies that legitimate
// cross-provider corroboration is preserved when there is sufficient positive
// evidence of independence (different providers, documents, authors, content).
func TestAreIndependent_DistinctContentCrossProvider(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "user_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
		content: "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q2", author: "user_b",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
		content: "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if !r.areIndependent(a, b) {
		t.Error("cross-provider evidence with distinct documents, authors, and content must remain independent")
	}
}

// TestAreIndependent_BothURLsEmpty: an empty source URL carries no identity,
// so a pair with both URLs empty must not be independent regardless of other
// metadata.
func TestAreIndependent_BothURLsEmpty(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	a := extEvidence{
		id: 1, sourceURL: "", author: "user_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
		content: "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "", author: "user_b",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
		content: "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("a pair with both source URLs empty must not be independent")
	}
}

// TestAreIndependent_OneURLEmpty: one empty URL and one non-empty URL must
// not be independent, even though the URLs differ.
func TestAreIndependent_OneURLEmpty(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	a := extEvidence{
		id: 1, sourceURL: "", author: "user_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
		content: "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "user_b",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
		content: "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("a pair with one empty source URL must not be independent")
	}
}

// TestAreIndependent_WhitespaceOnlyURL: a whitespace-only URL is treated as
// empty and must not be independent.
func TestAreIndependent_WhitespaceOnlyURL(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	a := extEvidence{
		id: 1, sourceURL: "   \t ", author: "user_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
		content: "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "user_b",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
		content: "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("a pair with a whitespace-only source URL must not be independent")
	}
}

// TestAreIndependent_AuthorWhitespaceNormalization: the same author with
// different surrounding whitespace must be treated as the same author, even
// across different providers/documents. The complementary case (genuinely
// different authors, with or without surrounding whitespace) must remain
// independent.
func TestAreIndependent_AuthorWhitespaceNormalization(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "user_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
		content: "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "  user_a\t",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
		content: "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("the same author with differing surrounding whitespace must not count as independent")
	}

	b.author = " user_b "
	if !r.areIndependent(a, b) {
		t.Error("distinct authors must remain independent even with surrounding whitespace")
	}
}

// TestAreIndependent_ProviderDiffersMissingAuthors: different verified
// providers with missing author metadata and distinct non-empty URLs confirm
// the intended provider-level independence behaviour: provider identity is
// positive metadata, while the missing author field itself never establishes
// independence.
func TestAreIndependent_ProviderDiffersMissingAuthors(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "",
		sourceProvider: "hackernews",
		content:        "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "",
		sourceProvider: "stackexchange",
		content:        "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if !r.areIndependent(a, b) {
		t.Error("different verified providers with distinct non-empty URLs must remain independent even without author metadata")
	}
}

// TestAreIndependent_BothProvidersEmpty: with both provider values empty and
// no other positive metadata (no authors, no document_ids), independence must
// be false: missing provider metadata never establishes independence.
func TestAreIndependent_BothProvidersEmpty(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "",
		sourceProvider: "",
		content:        "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "",
		sourceProvider: "",
		content:        "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("a pair with both provider values empty must not be independent")
	}
}

// TestAreIndependent_OneProviderEmpty: when one provider value is empty and
// the other populated, provider identity alone must not establish
// independence; with no authors or document_ids the pair is not
// independent.
func TestAreIndependent_OneProviderEmpty(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "",
		sourceProvider: "hackernews",
		content:        "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "",
		sourceProvider: "",
		content:        "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("a missing/empty provider value must not establish independence on its own")
	}
}

// TestAreIndependent_DistinctProvidersRemainIndependent: two different,
// non-empty providers with distinct URLs and no duplicate-content rejection
// remain independent even without author or document metadata.
func TestAreIndependent_DistinctProvidersRemainIndependent(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "",
		sourceProvider: "hackernews",
		content:        "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "",
		sourceProvider: "stackexchange",
		content:        "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if !r.areIndependent(a, b) {
		t.Error("distinct, present providers must remain a positive independence signal")
	}
}

// TestAreIndependent_SameURLWithWhitespace: a URL that is identical after
// trimming surrounding whitespace is the same URL and must be rejected. The
// pair shares one provider, has no author or document metadata, so no other
// positive condition can carry it.
func TestAreIndependent_SameURLWithWhitespace(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://se.com/q1", author: "",
		sourceProvider: "stackexchange",
		content:        "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: " https://se.com/q1 ", author: "",
		sourceProvider: "stackexchange",
		content:        "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("the same URL with surrounding whitespace must be rejected as the same URL")
	}
}

// TestAreIndependent_WhitespaceOnlyURLDifference: URLs that differ ONLY by
// surrounding whitespace normalize to the same URL and must be rejected.
// Same provider, no author or document metadata: no other positive condition
// applies.
func TestAreIndependent_WhitespaceOnlyURLDifference(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://se.com/q1 ", author: "",
		sourceProvider: "stackexchange",
		content:        "database connection pool times out under concurrent load in production",
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q1", author: "",
		sourceProvider: "stackexchange",
		content:        "cron scheduler deadlocks when the job queue overflows at midnight",
	}
	if r.areIndependent(a, b) {
		t.Error("URLs differing only by surrounding whitespace must be rejected as the same URL")
	}
}

// --- corroboration gate tests (database-backed, via hasValidCorroboration) ---

// TestCorroboration_SameDiscussionDifferentComments: two evidence items that
// are different comments/documents of the same discussion (near-identical
// content, different URLs, different document_ids, different authors, same
// provider) must NOT establish cross-source corroboration.
func TestCorroboration_SameDiscussionDifferentComments(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1, doc2 := int64(100), int64(200)
	// Same underlying discussion duplicated across two documents (e.g. a
	// question and its accepted answer, or two cross-posted threads).
	sharedContent := "database connection pool times out under concurrent load in production"
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q1", "user_a", "stackexchange", &doc1, "bug_report", sharedContent)
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q1/a1", "user_b", "stackexchange", &doc2, "bug_report", sharedContent)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("different comments/documents of the same discussion must not count as independent sources")
	}
}

// TestCorroboration_SameContentDifferentProviders: identical content under
// different URLs and providers (a cross-posted discussion) must NOT
// establish corroboration.
func TestCorroboration_SameContentDifferentProviders(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1, doc2 := int64(100), int64(200)
	sharedContent := "database connection pool times out under concurrent load in production"
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "hn.com/item1", "user_a", "hackernews", &doc1, "bug_report", sharedContent)
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q1", "user_b", "stackexchange", &doc2, "bug_report", sharedContent)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("the same content under different URLs/providers must not count as independent corroboration")
	}
}

// TestCorroboration_SameAuthorMultipleDocuments: the same author repeating
// themselves across multiple documents is not independent corroboration,
// even when the content differs between the documents.
func TestCorroboration_SameAuthorMultipleDocuments(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1, doc2 := int64(100), int64(200)
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "hn.com/item1", "user_a", "hackernews", &doc1, "bug_report", "database connection pool times out under concurrent load in production")
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q2", "user_a", "stackexchange", &doc2, "bug_report", "cron scheduler deadlocks when the job queue overflows at midnight")
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("the same author across multiple documents must not count as independent corroboration")
	}
}

// TestCorroboration_MissingAuthorNoDocumentIdentity: with missing author AND
// missing document metadata, differing URLs alone must never establish
// independence.
func TestCorroboration_MissingAuthorNoDocumentIdentity(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q1", "", "stackexchange", nil, "bug_report", "database connection pool times out under concurrent load in production")
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q2", "", "stackexchange", nil, "bug_report", "cron scheduler deadlocks when the job queue overflows at midnight")
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("missing author/document metadata must never be treated as proof of independence")
	}
}

// TestCorroboration_DistinctDocumentsWithoutAuthors pins the complementary
// boundary: when author metadata is missing but document identity IS present
// (distinct document_ids) and the content is clearly different, independence
// is established by the positive document-identity evidence — not by the
// missing author metadata. This preserves legitimate corroboration.
func TestCorroboration_DistinctDocumentsWithoutAuthors(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1, doc2 := int64(100), int64(200)
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q1", "", "stackexchange", &doc1, "bug_report", "database connection pool times out under concurrent load in production")
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q2", "", "stackexchange", &doc2, "bug_report", "cron scheduler deadlocks when the job queue overflows at midnight")
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if !r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("distinct documents with clearly different content must remain independent even without author metadata")
	}
}

// TestCorroboration_GenuinelyIndependentCrossProvider is the regression guard
// for requirement 5: genuine cross-provider corroboration (different
// providers, distinct documents, distinct authors, clearly different
// content) must still advance the opportunity.
func TestCorroboration_GenuinelyIndependentCrossProvider(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1, doc2 := int64(100), int64(200)
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "hn.com/item1", "user_a", "hackernews", &doc1, "bug_report", "database connection pool times out under concurrent load in production")
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q2", "user_b", "stackexchange", &doc2, "bug_report", "cron scheduler deadlocks when the job queue overflows at midnight")
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if !r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("genuinely independent cross-provider evidence must establish corroboration")
	}
}

// TestCorroboration_DuplicateContentBlocksCrossProvider verifies end-to-end
// that the new duplicate-content rule blocks a two-provider pair whose
// content is duplicated, even though providers, documents, and authors all
// differ.
func TestCorroboration_DuplicateContentBlocksCrossProvider(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1, doc2 := int64(100), int64(200)
	// Same discussion cross-posted to two providers with metadata attached.
	sharedContent := "database connection pool times out under concurrent load in production"
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "hn.com/item1", "user_a", "hackernews", &doc1, "bug_report", sharedContent)
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "se.com/q1", "user_b", "stackexchange", &doc2, "bug_report", sharedContent)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	if r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("cross-provider evidence with duplicated content must not establish corroboration")
	}
}

// TestCorroboration_OnlyOneEvidenceNoPairs: a single qualifying external
// evidence item can never form an independent pair; corroboration stays
// false (guards the len(evidences) < 2 path against accidental changes).
func TestCorroboration_OnlyOneEvidenceNoPairs(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")
	doc1 := int64(100)
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "hn.com/item1", "user_a", "hackernews", &doc1, "bug_report", "database connection pool times out under concurrent load in production")
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)

	if r.hasValidCorroboration(context.Background(), oppID) {
		t.Error("a single external evidence item must not establish corroboration")
	}
}
