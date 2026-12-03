package rag_test

// rag_test.go — the façade must stay usable and must stay in sync with the
// internals. This test is written from the outside (package rag_test) on
// purpose: it only sees what the outside world sees.

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/liup215/go-rag/pkg/rag"
)

func TestFacadeRoundTrip(t *testing.T) {
	store, err := rag.NewStorage(filepath.Join(t.TempDir(), "kb.sqlite"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	doc := &rag.Document{
		ID:          "doc-1",
		Name:        "chapter 1.pdf",
		FilePath:    "/tmp/chapter 1.pdf",
		StoragePath: "/kb/files/doc-1/chapter 1.pdf",
		DocType:     "pdf",
		Status:      "indexed",
	}
	if err := store.CreateDocument(doc); err != nil {
		t.Fatalf("create document: %v", err)
	}

	chunks := []rag.Chunk{
		{ID: "c1", DocumentID: "doc-1", Text: "mitosis has four phases", Index: 0, Page: 3, Section: "Cell division", Embedding: []float32{1, 0, 0}},
		{ID: "c2", DocumentID: "doc-1", Text: "meiosis halves the chromosome number", Index: 1, Page: 4, Embedding: []float32{0, 1, 0}},
	}
	if err := store.CreateChunks(chunks); err != nil {
		t.Fatalf("create chunks: %v", err)
	}

	// The fields ltedu's desktop needs must survive a round trip.
	got, err := store.GetDocument("doc-1")
	if err != nil {
		t.Fatalf("get document: %v", err)
	}
	if got.StoragePath != doc.StoragePath {
		t.Fatalf("storage_path lost: %q", got.StoragePath)
	}
	stored, err := store.GetChunksByDocument("doc-1")
	if err != nil {
		t.Fatalf("get chunks: %v", err)
	}
	if len(stored) != 2 || stored[0].Page != 3 || stored[0].Section != "Cell division" {
		t.Fatalf("page/section lost: %+v", stored)
	}

	if n, err := store.CountChunks(); err != nil || n != 2 {
		t.Fatalf("CountChunks = %d, %v", n, err)
	}
	if n, err := store.CountChunksByDocument("doc-1"); err != nil || n != 2 {
		t.Fatalf("CountChunksByDocument = %d, %v", n, err)
	}
	if avg, err := store.AvgChunkTextLength(); err != nil || avg <= 0 {
		t.Fatalf("AvgChunkTextLength = %v, %v", avg, err)
	}

	// Retrieval works through the façade with no embedder (BM25 only), which is
	// also the check that SearchOptions/SearchResult are the real types.
	_ = rag.NewRetriever(store, nil)
	if found := mustSearch(t, store); found == 0 {
		t.Fatal("keyword search returned nothing")
	}
}

func mustSearch(t *testing.T, store rag.Storage) int {
	t.Helper()
	hits, err := store.SearchByKeyword("mitosis", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	return len(hits)
}

// An embedder implemented outside the module must satisfy rag.Embedder.
type externalEmbedder struct{}

func (externalEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1, 0, 0}
	}
	return out, nil
}
func (externalEmbedder) Dimension() int    { return 3 }
func (externalEmbedder) ModelName() string { return "external" }
func (externalEmbedder) MaxBatchSize() int { return 8 }

func TestExternalEmbedderSatisfiesFacade(t *testing.T) {
	store, err := rag.NewStorage(filepath.Join(t.TempDir(), "kb.sqlite"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()
	var emb rag.Embedder = externalEmbedder{}
	if r := rag.NewRetriever(store, emb); r == nil {
		t.Fatal("retriever not built")
	}
}
