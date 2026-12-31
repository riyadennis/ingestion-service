package business

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// ErrNoExtractableText means a stored object has no text to index — an image, or
// a binary octet-stream payload. The Indexer treats it as a skip, not a failure:
// the file is still stored and fetchable, it just won't appear in content search.
var ErrNoExtractableText = errors.New("no extractable text for content type")

// ExtractText returns the UTF-8 text content of an uploaded object so it can be
// embedded. PDFs are parsed to plain text; text/* and octet-stream payloads pass
// through only when they are valid UTF-8 (so a binary file mislabelled as
// octet-stream is skipped rather than embedded as garbage). Everything else
// (images, unknown binary types) returns ErrNoExtractableText.
func ExtractText(contentType string, data []byte) (string, error) {
	switch {
	case strings.HasPrefix(contentType, "application/pdf"):
		return extractPDF(data)
	case strings.HasPrefix(contentType, "text/"),
		contentType == "application/octet-stream",
		contentType == "":
		if !utf8.Valid(data) {
			return "", ErrNoExtractableText
		}
		return string(data), nil
	default:
		return "", ErrNoExtractableText
	}
}

// extractPDF pulls the plain text out of a PDF's bytes. ledongthuc/pdf reads via
// an io.ReaderAt + size, both of which an in-memory byte slice satisfies, so no
// temp file is needed.
func extractPDF(data []byte) (string, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	textReader, err := r.GetPlainText()
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(textReader); err != nil {
		return "", err
	}
	return buf.String(), nil
}
