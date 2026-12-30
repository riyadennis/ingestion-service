package embedding

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/stretchr/testify/assert"
	"golang.org/x/time/rate"
)

// fakeBedrock is a stand-in for the Bedrock runtime client. It records the
// request body it was handed and returns a canned response (or error).
type fakeBedrock struct {
	resp    []byte
	err     error
	gotBody []byte
}

func (f *fakeBedrock) InvokeModel(_ context.Context, in *bedrockruntime.InvokeModelInput,
	_ ...func(*bedrockruntime.Options)) (*bedrockruntime.InvokeModelOutput, error) {
	f.gotBody = in.Body
	if f.err != nil {
		return nil, f.err
	}
	return &bedrockruntime.InvokeModelOutput{Body: f.resp}, nil
}

func newTestBedrock(fake *fakeBedrock) *Bedrock {
	return &Bedrock{
		client:     fake,
		modelID:    defaultModel,
		dimensions: defaultDimension,
		// Allowing a large burst keeps the rate limiter out of the way in tests.
		limiter: rate.NewLimiter(rate.Inf, 1),
	}
}

func TestBedrockEmbed(t *testing.T) {
	want := []float32{0.1, 0.2, 0.3}
	respBody, err := json.Marshal(titanResponse{Embedding: want, InputTextTokenCount: 3})
	assert.NoError(t, err)

	fake := &fakeBedrock{resp: respBody}
	b := newTestBedrock(fake)

	got, err := b.Embed(context.Background(), "hello world")
	assert.NoError(t, err)
	assert.Equal(t, want, got)

	// The request body must be Titan's shape with normalize on and the
	// configured dimensions.
	var sent titanRequest
	assert.NoError(t, json.Unmarshal(fake.gotBody, &sent))
	assert.Equal(t, "hello world", sent.InputText)
	assert.Equal(t, defaultDimension, sent.Dimensions)
	assert.True(t, sent.Normalize)
}

func TestBedrockEmbedErrors(t *testing.T) {
	t.Run("invoke error propagates", func(t *testing.T) {
		b := newTestBedrock(&fakeBedrock{err: errors.New("throttled")})
		_, err := b.Embed(context.Background(), "x")
		assert.Error(t, err)
	})

	t.Run("empty embedding is rejected", func(t *testing.T) {
		respBody, _ := json.Marshal(titanResponse{Embedding: nil})
		b := newTestBedrock(&fakeBedrock{resp: respBody})
		_, err := b.Embed(context.Background(), "x")
		assert.ErrorIs(t, err, errEmptyEmbedding)
	})

	t.Run("malformed json is rejected", func(t *testing.T) {
		b := newTestBedrock(&fakeBedrock{resp: []byte("{not json")})
		_, err := b.Embed(context.Background(), "x")
		assert.Error(t, err)
	})
}
