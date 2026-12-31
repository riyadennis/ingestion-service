package business

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChunkText(t *testing.T) {
	scenarios := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "empty string yields no chunks",
			text: "",
			want: nil,
		},
		{
			name: "whitespace only yields no chunks",
			text: "   \n\t ",
			want: nil,
		},
		{
			name: "short text is a single trimmed chunk",
			text: "  hello world  ",
			want: []string{"hello world"},
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			assert.Equal(t, scenario.want, ChunkText(scenario.text))
		})
	}
}

// TestChunkRunes exercises the windowing with small sizes so boundary and
// overlap behaviour is readable.
func TestChunkRunes(t *testing.T) {
	scenarios := []struct {
		name    string
		text    string
		size    int
		overlap int
		want    []string
	}{
		{
			name:    "splits into overlapping windows",
			text:    "abcdefghij",
			size:    4,
			overlap: 1,
			// step = 3: [0:4]=abcd, [3:7]=defg, [6:10]=ghij, then stop at end
			want: []string{"abcd", "defg", "ghij"},
		},
		{
			name:    "final window is clamped to the end",
			text:    "abcdefgh",
			size:    5,
			overlap: 2,
			// step = 3: [0:5]=abcde, [3:8]=defgh (clamped), stop
			want: []string{"abcde", "defgh"},
		},
		{
			name:    "non-positive step falls back to size (no overlap, no infinite loop)",
			text:    "abcdef",
			size:    3,
			overlap: 5,
			want:    []string{"abc", "def"},
		},
		{
			name:    "multibyte runes are never split",
			text:    "héllo wörld",
			size:    6,
			overlap: 0,
			want:    []string{"héllo ", "wörld"},
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			got := chunkRunes(scenario.text, scenario.size, scenario.overlap)
			assert.Equal(t, scenario.want, got)
			// Every chunk must stay within the size bound (in runes).
			for _, c := range got {
				assert.LessOrEqual(t, len([]rune(c)), scenario.size)
			}
		})
	}
}

// TestChunkTextCoversWholeInput guards the invariant that chunking loses no
// content: the concatenation of chunks (minus overlap) reproduces the input.
func TestChunkTextCoversWholeInput(t *testing.T) {
	text := strings.Repeat("the quick brown fox ", 300) // ~6000 runes, forces many windows
	chunks := chunkRunes(text, defaultChunkRunes, defaultOverlapRunes)
	assert.Greater(t, len(chunks), 1, "long text should produce multiple chunks")

	// Reassemble by dropping the overlap prefix from every chunk after the first.
	var rebuilt strings.Builder
	rebuilt.WriteString(chunks[0])
	for _, c := range chunks[1:] {
		runes := []rune(c)
		rebuilt.WriteString(string(runes[defaultOverlapRunes:]))
	}
	assert.Equal(t, strings.TrimSpace(text), rebuilt.String())
}
