package business

import "strings"

const (
	// defaultChunkRunes caps a chunk's size. It sits well under Titan v2's input
	// limit and keeps each embedded passage topically tight so similarity scores
	// stay meaningful.
	defaultChunkRunes = 1000
	// defaultOverlapRunes is repeated at the start of the next chunk so a sentence
	// straddling a boundary still appears whole in at least one chunk.
	defaultOverlapRunes = 150
)

// ChunkText splits text into overlapping fixed-size windows suitable for
// embedding. It operates on runes (not bytes) so multibyte characters are never
// split in half, and returns nil for empty or whitespace-only input.
// Deterministic: the same input always yields the same chunks, which keeps
// indexing reproducible and the behaviour easy to table-test.
func ChunkText(text string) []string {
	return chunkRunes(text, defaultChunkRunes, defaultOverlapRunes)
}

// chunkRunes is the parameterised core of ChunkText, kept separate so tests can
// exercise boundary behaviour with small, readable window sizes.
func chunkRunes(text string, size, overlap int) []string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	runes := []rune(trimmed)
	if len(runes) <= size {
		return []string{trimmed}
	}

	// step is how far the window advances each iteration. Guard against a
	// non-positive step (overlap >= size) that would otherwise loop forever.
	step := size - overlap
	if step <= 0 {
		step = size
	}

	var chunks []string
	for start := 0; start < len(runes); start += step {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[start:end]))
		if end == len(runes) {
			break
		}
	}
	return chunks
}
