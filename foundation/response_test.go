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
