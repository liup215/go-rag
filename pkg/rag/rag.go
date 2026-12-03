// Package rag is go-rag's public API: the storage, embedding and retrieval
// types the CLI is built on, for programs that embed go-rag instead of shelling
// out to it.
//
// Everything here is a type alias, not a wrapper. That is deliberate: a value
// obtained from this package is the same type as the one the internal packages
// use, so an interface implemented on either side satisfies the other, and no
// conversion is ever needed. As a consequence the internal packages stay free to
// be reorganised — this file is the part outside code may rely on.
package rag

import (
	"github.com/liup215/go-rag/internal/embedder"
	"github.com/liup215/go-rag/internal/retriever"
	"github.com/liup215/go-rag/internal/storage"
)

type (
	// Storage is the persistence layer: documents, chunks, wiki, statistics.
	Storage       = storage.Storage
	Document      = storage.Document
	DocumentQuery = storage.DocumentQuery
	Chunk         = storage.Chunk
	SearchResult  = storage.SearchResult
	WikiIndex     = storage.WikiIndex
	WikiEntry     = storage.WikiEntry

	// Embedder turns text into vectors. Implementations outside this module
	// only need this interface.
	Embedder = embedder.Embedder

	// Retriever performs hybrid search (vector + BM25, fused with reciprocal
	// rank fusion) and returns chunks with scores.
	Retriever     = retriever.Retriever
	SearchOptions = retriever.SearchOptions
	Reranker      = retriever.Reranker
)

// NewStorage opens (or creates) a knowledge base at dbPath.
func NewStorage(dbPath string) (Storage, error) {
	return storage.NewStorage(dbPath)
}

// NewRetriever builds a retriever over store. A nil embedder means BM25-only
// keyword search.
func NewRetriever(store Storage, emb Embedder) *Retriever {
	return retriever.NewRetriever(store, emb)
}

// NewOpenAIEmbedder returns an OpenAI-compatible embedding client (OpenAI,
// SiliconFlow, Ollama's OpenAI endpoint, …).
func NewOpenAIEmbedder(apiKey, baseURL, model string) Embedder {
	return embedder.NewOpenAIEmbedder(apiKey, baseURL, model)
}
