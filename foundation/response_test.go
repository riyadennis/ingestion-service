package foundation

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewResponse(t *testing.T) {
	res := NewResponse(http.StatusOK, "all good", "")
	assert.Equal(t, http.StatusOK, res.Status)
	assert.Equal(t, "all good", res.Message)
	assert.Empty(t, res.ErrorCode)
}

func TestJSONResponse(t *testing.T) {
	w := httptest.NewRecorder()

	err := JSONResponse(w, http.StatusCreated, "created", "")
	assert.NoError(t, err)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	var res Response
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.Equal(t, http.StatusCreated, res.Status)
	assert.Equal(t, "created", res.Message)
	assert.Empty(t, res.ErrorCode)
}

func TestErrorResponse(t *testing.T) {
	w := httptest.NewRecorder()

	ErrorResponse(w, http.StatusBadRequest, errors.New("bad input"), InvalidRequest)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	var res Response
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.Equal(t, http.StatusBadRequest, res.Status)
	assert.Equal(t, "bad input", res.Message)
	assert.Equal(t, InvalidRequest, res.ErrorCode)
}

func TestCustomError(t *testing.T) {
	ce := &CustomError{Code: InvalidRequest, Err: errors.New("boom")}
	assert.Equal(t, "boom", ce.Error())
}

// failingWriter is an http.ResponseWriter whose body Write always fails, so the
// json-encode error path in JSONResponse can be exercised.
type failingWriter struct {
	header http.Header
	code   int
}

func (f *failingWriter) Header() http.Header {
	if f.header == nil {
		f.header = http.Header{}
	}
	return f.header
}

func (f *failingWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("write failed")
}

func (f *failingWriter) WriteHeader(code int) { f.code = code }

func TestJSONResponseEncodeError(t *testing.T) {
	w := &failingWriter{}

	err := JSONResponse(w, http.StatusOK, "ok", "")

	assert.Error(t, err)
	// The status is written before the body, so it is still set even when the
	// encode fails.
	assert.Equal(t, http.StatusOK, w.code)
}
