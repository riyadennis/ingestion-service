package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// defaultOllamaURL is where a local Ollama daemon listens.
	defaultOllamaURL = "http://localhost:11434"
	// defaultOllamaModel outputs 1024-dim vectors, matching the pgvector
	// vector(1024) column — so it is interchangeable with Titan v2 with no
	// migration change. A model with a different dimensionality (e.g.
	// nomic-embed-text at 768) would require changing VECTOR_DIM and the schema.
	defaultOllamaModel = "mxbai-embed-large"
)

// Ollama embeds text via a local Ollama daemon's /api/embed endpoint. It is a
// drop-in alternative to Bedrock for local development (no AWS account needed),
// satisfying business.Embedder structurally just like *Bedrock.
type Ollama struct {
	client  *http.Client
	baseURL string
	model   string
}

// NewOllamaFromEnv builds an Ollama embedder from OLLAMA_URL and OLLAMA_MODEL,
// falling back to a local daemon + mxbai-embed-large.
func NewOllamaFromEnv() *Ollama {
	return NewOllama(envOr("OLLAMA_URL", defaultOllamaURL), envOr("OLLAMA_MODEL", defaultOllamaModel))
}

// NewOllama builds an Ollama embedder for an explicit base URL and model.
func NewOllama(baseURL, model string) *Ollama {
	return &Ollama{
		// Local inference is fast but the first call may block while the model
		// loads into memory, so the timeout is generous.
		client:  &http.Client{Timeout: 60 * time.Second},
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
	}
}

// ollamaEmbedRequest / ollamaEmbedResponse are the /api/embed wire shapes. A
// single string input yields a one-element embeddings array.
type ollamaEmbedRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

type ollamaEmbedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
}

// Embed returns the embedding vector for text from the local Ollama daemon.
func (o *Ollama) Embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(ollamaEmbedRequest{Model: o.model, Input: text})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama embed request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("ollama embed %s: status %d: %s", o.model, resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var er ollamaEmbedResponse
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		return nil, fmt.Errorf("decode ollama response: %w", err)
	}
	if len(er.Embeddings) == 0 || len(er.Embeddings[0]) == 0 {
		return nil, errEmptyEmbedding
	}
	return er.Embeddings[0], nil
}
