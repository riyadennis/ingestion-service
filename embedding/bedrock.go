// Package embedding provides the concrete Embedder implementation backed by
// Amazon Bedrock's Titan Embeddings V2 model. It mirrors the storage package:
// a thin client wrapper that the business layer depends on only through the
// business.Embedder interface (satisfied structurally), so this package never
// imports business and the dependency points inward.
package embedding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"golang.org/x/time/rate"
)

const (
	// defaultModel is Titan Embeddings V2. Embeddings use InvokeModel, not the
	// Converse API (which is text/chat only).
	defaultModel = "amazon.titan-embed-text-v2:0"
	// defaultDimension is Titan v2's full-fidelity output. Must match the
	// vector(N) column width in the pgvector migration.
	defaultDimension = 1024
	// defaultRPS rate-limits InvokeModel calls so bulk indexing of a large
	// document stays under the Bedrock quota and avoids ThrottlingException.
	defaultRPS = 5.0
)

var errEmptyEmbedding = errors.New("bedrock returned an empty embedding")

// bedrockClient is the slice of *bedrockruntime.Client the embedder uses,
// extracted so tests can inject a fake that returns canned Titan JSON.
type bedrockClient interface {
	InvokeModel(ctx context.Context, params *bedrockruntime.InvokeModelInput,
		optFns ...func(*bedrockruntime.Options)) (*bedrockruntime.InvokeModelOutput, error)
}

// Config holds the embedder's tunables, all sourced from the environment in
// NewFromEnv but injectable directly for tests.
type Config struct {
	Region     string
	ModelID    string
	Dimensions int
	RPS        float64
}

// Bedrock embeds text via Titan Embeddings V2.
type Bedrock struct {
	client     bedrockClient
	modelID    string
	dimensions int
	limiter    *rate.Limiter
}

// titanRequest / titanResponse are the Titan Embed Text v2 wire shapes. Titan's
// InvokeModel body is provider-specific; using another provider's shape yields a
// "Malformed input request" error.
type titanRequest struct {
	InputText  string `json:"inputText"`
	Dimensions int    `json:"dimensions"`
	Normalize  bool   `json:"normalize"`
}

type titanResponse struct {
	Embedding           []float32 `json:"embedding"`
	InputTextTokenCount int       `json:"inputTextTokenCount"`
}

// NewFromEnv builds a Bedrock embedder from AWS_REGION, BEDROCK_MODEL,
// VECTOR_DIM and EMBED_RPS, falling back to the Titan v2 defaults. Credentials
// and region resolve through the standard AWS config chain.
func NewFromEnv(ctx context.Context) (*Bedrock, error) {
	return New(ctx, Config{
		Region:     os.Getenv("AWS_REGION"),
		ModelID:    envOr("BEDROCK_MODEL", defaultModel),
		Dimensions: envIntOr("VECTOR_DIM", defaultDimension),
		RPS:        envFloatOr("EMBED_RPS", defaultRPS),
	})
}

// New builds a Bedrock embedder from an explicit Config.
func New(ctx context.Context, cfg Config) (*Bedrock, error) {
	loadOpts := []func(*awsconfig.LoadOptions) error{
		// Adaptive retry smooths over transient ThrottlingException bursts.
		awsconfig.WithRetryMode(aws.RetryModeAdaptive),
	}
	if cfg.Region != "" {
		loadOpts = append(loadOpts, awsconfig.WithRegion(cfg.Region))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	rps := cfg.RPS
	if rps <= 0 {
		rps = defaultRPS
	}
	dims := cfg.Dimensions
	if dims <= 0 {
		dims = defaultDimension
	}
	model := cfg.ModelID
	if model == "" {
		model = defaultModel
	}

	return &Bedrock{
		client:     bedrockruntime.NewFromConfig(awsCfg),
		modelID:    model,
		dimensions: dims,
		limiter:    rate.NewLimiter(rate.Limit(rps), 1),
	}, nil
}

// Embed returns the embedding vector for text. It blocks on the rate limiter
// first (respecting ctx cancellation) so callers embedding many chunks in a loop
// stay within the configured RPS.
func (b *Bedrock) Embed(ctx context.Context, text string) ([]float32, error) {
	if err := b.limiter.Wait(ctx); err != nil {
		return nil, err
	}

	body, err := json.Marshal(titanRequest{
		InputText:  text,
		Dimensions: b.dimensions,
		Normalize:  true,
	})
	if err != nil {
		return nil, err
	}

	out, err := b.client.InvokeModel(ctx, &bedrockruntime.InvokeModelInput{
		ModelId:     aws.String(b.modelID),
		ContentType: aws.String("application/json"),
		Accept:      aws.String("application/json"),
		Body:        body,
	})
	if err != nil {
		return nil, fmt.Errorf("bedrock invoke %s: %w", b.modelID, err)
	}

	var resp titanResponse
	if err := json.Unmarshal(out.Body, &resp); err != nil {
		return nil, fmt.Errorf("decode titan response: %w", err)
	}
	if len(resp.Embedding) == 0 {
		return nil, errEmptyEmbedding
	}
	return resp.Embedding, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envFloatOr(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}
