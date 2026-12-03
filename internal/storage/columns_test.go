package storage

// columns_test.go — fields added after the first release: storage_path on
// documents, page/section on chunks, the corpus statistics, the schema
// migration for databases created before them, and the display-name repair.

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func openTestStorage(t *testing.T, path string) *SQLiteStorage {
	t.Helper()
	s, err := NewSQLiteStorage(path)
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}
	return s
}

func TestDocumentStoragePathRoundTrip(t *testing.T) {
	s := openTestStorage(t, filepath.Join(t.TempDir(), "db.sqlite"))
	defer s.Close()

	doc := &Document{
		ID:          "doc-1",
		Name:        "chapter 1.pdf",
		FilePath:    "/home/me/chapter 1.pdf",
		StoragePath: "/kb/files/doc-1/chapter 1.pdf",
		DocType:     "pdf",
		Status:      "indexed",
	}
	if err := s.CreateDocument(doc); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := s.GetDocument("doc-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.StoragePath != doc.StoragePath {
		t.Fatalf("storage_path = %q, want %q", got.StoragePath, doc.StoragePath)
	}
	if got.FilePath != doc.FilePath {
		t.Fatalf("file_path = %q, want %q", got.FilePath, doc.FilePath)
	}

	docs, err := s.ListDocuments(DocumentQuery{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(docs) != 1 || docs[0].StoragePath != doc.StoragePath {
		t.Fatalf("list lost storage_path: %+v", docs)
	}
}

func TestChunkPageAndSectionRoundTrip(t *testing.T) {
	s := openTestStorage(t, filepath.Join(t.TempDir(), "db.sqlite"))
	defer s.Close()

	createTestDocument(t, s, "doc-1", "a.pdf", "/tmp/a.pdf", "pdf", "indexed")
	chunks := []Chunk{
		{ID: "c1", DocumentID: "doc-1", Text: "mitosis", Index: 0, Page: 3, Section: "Cell division"},
		{ID: "c2", DocumentID: "doc-1", Text: "meiosis", Index: 1}, // no page information
	}
	if err := s.CreateChunks(chunks); err != nil {
		t.Fatalf("create chunks: %v", err)
	}

	got, err := s.GetChunkByIndex("doc-1", 0)
	if err != nil || got == nil {
		t.Fatalf("get chunk: %v", err)
	}
	if got.Page != 3 || got.Section != "Cell division" {
		t.Fatalf("page/section lost: %+v", got)
	}

	all, err := s.GetChunksByDocument("doc-1")
	if err != nil {
		t.Fatalf("chunks: %v", err)
	}
	if len(all) != 2 || all[1].Page != 0 || all[1].Section != "" {
		t.Fatalf("unknown page/section should stay zero-valued: %+v", all)
	}
}

func TestCorpusStatistics(t *testing.T) {
	s := openTestStorage(t, filepath.Join(t.TempDir(), "db.sqlite"))
	defer s.Close()

	createTestDocument(t, s, "doc-1", "a.pdf", "/tmp/a.pdf", "pdf", "indexed")
	createTestDocument(t, s, "doc-2", "b.pdf", "/tmp/b.pdf", "pdf", "error")

	if err := s.CreateChunks([]Chunk{
		{ID: "c1", DocumentID: "doc-1", Text: "abcdef", Index: 0},
		{ID: "c2", DocumentID: "doc-1", Text: "abcd", Index: 1},
		{ID: "c3", DocumentID: "doc-2", Text: "ab", Index: 0},
	}); err != nil {
		t.Fatalf("create chunks: %v", err)
	}

	if n, err := s.CountChunks(); err != nil || n != 3 {
		t.Fatalf("CountChunks = %d, %v", n, err)
	}
	if n, err := s.CountChunksByDocument("doc-1"); err != nil || n != 2 {
		t.Fatalf("CountChunksByDocument = %d, %v", n, err)
	}
	if n, err := s.CountChunksByDocument("nope"); err != nil || n != 0 {
		t.Fatalf("CountChunksByDocument(unknown) = %d, %v", n, err)
	}
	avg, err := s.AvgChunkTextLength()
	if err != nil {
		t.Fatalf("avg: %v", err)
	}
	if avg != 4 { // (6+4+2)/3
		t.Fatalf("AvgChunkTextLength = %v, want 4", avg)
	}

	// Failed documents stay reachable through the existing query, so no
	// dedicated ListFailedDocuments method is needed.
	failed, err := s.ListDocuments(DocumentQuery{Filters: map[string][]string{"status": {"error"}}})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(failed) != 1 || failed[0].ID != "doc-2" {
		t.Fatalf("failed docs = %+v", failed)
	}
}

func TestCorpusStatisticsOnEmptyStore(t *testing.T) {
	s := openTestStorage(t, filepath.Join(t.TempDir(), "db.sqlite"))
	defer s.Close()

	if n, err := s.CountChunks(); err != nil || n != 0 {
		t.Fatalf("CountChunks = %d, %v", n, err)
	}
	// AVG over no rows is NULL; it must not surface as an error.
	if avg, err := s.AvgChunkTextLength(); err != nil || avg != 0 {
		t.Fatalf("AvgChunkTextLength = %v, %v", avg, err)
	}
}

// A database created before page/section/storage_path existed must gain them on
// open, keeping the rows it already had.
func TestOpenMigratesLegacySchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	legacy := []string{
		`CREATE TABLE documents (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			file_path TEXT NOT NULL,
			doc_type TEXT NOT NULL,
			content_type TEXT,
			status TEXT NOT NULL,
			error TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE chunks (
			id TEXT PRIMARY KEY,
			document_id TEXT NOT NULL,
			text TEXT NOT NULL,
			chunk_index INTEGER NOT NULL,
			embedding BLOB,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO documents (id, name, file_path, doc_type, status)
			VALUES ('legacy-1', 'old.pdf', '/tmp/old.pdf', 'pdf', 'indexed')`,
		`INSERT INTO chunks (id, document_id, text, chunk_index)
			VALUES ('legacy-c1', 'legacy-1', 'old text', 0)`,
	}
	for _, stmt := range legacy {
		if _, err := raw.Exec(stmt); err != nil {
			raw.Close()
			t.Fatalf("legacy schema: %v", err)
		}
	}
	raw.Close()

	s := openTestStorage(t, path)
	defer s.Close()

	doc, err := s.GetDocument("legacy-1")
	if err != nil || doc == nil {
		t.Fatalf("legacy document unreadable: %v", err)
	}
	if doc.StoragePath != "" {
		t.Fatalf("legacy row should read an empty storage_path, got %q", doc.StoragePath)
	}
	chunks, err := s.GetChunksByDocument("legacy-1")
	if err != nil || len(chunks) != 1 {
		t.Fatalf("legacy chunks unreadable: %v (%d)", err, len(chunks))
	}
	if chunks[0].Page != 0 || chunks[0].Section != "" {
		t.Fatalf("legacy chunk should have no page/section: %+v", chunks[0])
	}

	// And the new columns must be writable afterwards.
	if err := s.CreateChunks([]Chunk{{ID: "c2", DocumentID: "legacy-1", Text: "new", Index: 1, Page: 7, Section: "S"}}); err != nil {
		t.Fatalf("write after migration: %v", err)
	}
}

func TestOpenRepairsDocumentNamesStoredAsPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")

	first := openTestStorage(t, path)
	if err := first.CreateDocument(&Document{
		ID:       "doc-1",
		Name:     `C:\Users\me\Documents\Chapter 1.pdf`,
		FilePath: `C:\Users\me\Documents\Chapter 1.pdf`,
		DocType:  "pdf",
		Status:   "indexed",
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	second := openTestStorage(t, path)
	defer second.Close()

	got, err := second.GetDocument("doc-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Chapter 1.pdf" {
		t.Fatalf("name = %q, want the bare file name", got.Name)
	}
	if got.FilePath != `C:\Users\me\Documents\Chapter 1.pdf` {
		t.Fatalf("file_path must be untouched, got %q", got.FilePath)
	}
}

func TestOpenKeepsPlainDocumentNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")

	first := openTestStorage(t, path)
	if err := first.CreateDocument(&Document{
		ID:       "doc-2",
		Name:     "Campbell Biology 12th",
		FilePath: "/tmp/campbell.pdf",
		DocType:  "pdf",
		Status:   "indexed",
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	first.Close()

	second := openTestStorage(t, path)
	defer second.Close()

	got, err := second.GetDocument("doc-2")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Campbell Biology 12th" {
		t.Fatalf("custom title must survive, got %q", got.Name)
	}
}

// A vector must survive the storage round trip unchanged.
//
// This is the test that was missing for months: the encoder wrote uint32(f)
// instead of math.Float32bits(f), so every component in (-1, 1) - every
// component of a normalised embedding - was stored as 0 and read back as 0.
// Nothing failed: retrieval simply scored everything 0 against 0 and the vector
// half of hybrid search returned nothing, silently, for every document.
func TestEmbeddingRoundTripsExactly(t *testing.T) {
	s := openTestStorage(t, filepath.Join(t.TempDir(), "db.sqlite"))
	defer s.Close()

	createTestDocument(t, s, "doc-1", "a.pdf", "/tmp/a.pdf", "pdf", "indexed")

	// Values that a normalised embedding actually contains: all magnitudes
	// below 1, mixed signs, plus a tiny and a large one for good measure.
	want := []float32{0.0070472364, -0.013067346, 0.028303072, 0.5, -0.999, 1e-7, 1.5}
	if err := s.CreateChunks([]Chunk{{ID: "c1", DocumentID: "doc-1", Text: "t", Index: 0, Embedding: want}}); err != nil {
		t.Fatalf("create chunk: %v", err)
	}

	got, err := s.GetChunksByDocument("doc-1")
	if err != nil || len(got) != 1 {
		t.Fatalf("read chunks: %v (%d)", err, len(got))
	}
	if len(got[0].Embedding) != len(want) {
		t.Fatalf("dimension = %d, want %d", len(got[0].Embedding), len(want))
	}
	for i := range want {
		if got[0].Embedding[i] != want[i] {
			t.Fatalf("component %d = %v, want %v (vectors are being zeroed on write)",
				i, got[0].Embedding[i], want[i])
		}
	}

	// And the same through the single-chunk path.
	if err := s.CreateChunk(&Chunk{ID: "c2", DocumentID: "doc-1", Text: "t2", Index: 1, Embedding: want}); err != nil {
		t.Fatalf("create single chunk: %v", err)
	}
	single, err := s.GetChunkByIndex("doc-1", 1)
	if err != nil || single == nil {
		t.Fatalf("get chunk: %v", err)
	}
	if single.Embedding[0] != want[0] {
		t.Fatalf("single-chunk path zeroed the vector: %v", single.Embedding[0])
	}
}
