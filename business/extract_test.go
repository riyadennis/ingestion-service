package business

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractText(t *testing.T) {
	// A byte sequence that is not valid UTF-8, to exercise the binary-skip guard.
	invalidUTF8 := []byte{0xff, 0xfe, 0xfd}

	scenarios := []struct {
		name        string
		contentType string
		data        []byte
		want        string
		wantErr     error
	}{
		{
			name:        "plain text passes through",
			contentType: "text/plain",
			data:        []byte("hello world"),
			want:        "hello world",
		},
		{
			name:        "octet-stream of valid utf8 passes through",
			contentType: "application/octet-stream",
			data:        []byte("some notes"),
			want:        "some notes",
		},
		{
			name:        "empty content type is treated as text",
			contentType: "",
			data:        []byte("untyped text"),
			want:        "untyped text",
		},
		{
			name:        "octet-stream of binary is skipped",
			contentType: "application/octet-stream",
			data:        invalidUTF8,
			wantErr:     ErrNoExtractableText,
		},
		{
			name:        "jpeg image has no extractable text",
			contentType: "image/jpeg",
			data:        []byte{0xff, 0xd8, 0xff},
			wantErr:     ErrNoExtractableText,
		},
		{
			name:        "png image has no extractable text",
			contentType: "image/png",
			data:        []byte("\x89PNG"),
			wantErr:     ErrNoExtractableText,
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			got, err := ExtractText(scenario.contentType, scenario.data)
			if scenario.wantErr != nil {
				assert.ErrorIs(t, err, scenario.wantErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, scenario.want, got)
		})
	}
}

// TestExtractTextImageFixture confirms the real image fixture is skipped rather
// than embedded. image1.jpg lives in testdata/ alongside the other fixtures.
func TestExtractTextImageFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/image1.jpg")
	assert.NoError(t, err)

	_, err = ExtractText("image/jpeg", data)
	assert.ErrorIs(t, err, ErrNoExtractableText)
}

// TestExtractTextInvalidPDF ensures a payload labelled as PDF but not actually a
// PDF surfaces the parser error rather than panicking.
func TestExtractTextInvalidPDF(t *testing.T) {
	_, err := ExtractText("application/pdf", []byte("not a real pdf"))
	assert.Error(t, err)
}

// TestExtractTextPDFFixture exercises the PDF happy path: a real PDF is parsed to
// plain text. sample.pdf in testdata/ contains a single known sentence.
func TestExtractTextPDFFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/sample.pdf")
	assert.NoError(t, err)

	got, err := ExtractText("application/pdf", data)
	assert.NoError(t, err)
	assert.Contains(t, got, "Hello World from ingestion service test fixture.")
}
