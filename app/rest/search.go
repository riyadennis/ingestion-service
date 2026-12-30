package rest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/riyadennis/ingestion-service/business"
	"github.com/riyadennis/ingestion-service/foundation"
	"github.com/sirupsen/logrus"
)

var errInvalidSearchRequest = errors.New("invalid search request")

// SearchHandler serves content searches over the caller's own documents. Auth
// is per-request via CallerID, matching the other REST handlers.
type SearchHandler struct {
	Logger   *logrus.Logger
	auth     *business.Authenticator
	searcher *business.Searcher
}

func NewSearchHandler(logger *logrus.Logger, auth *business.Authenticator, searcher *business.Searcher) *SearchHandler {
	return &SearchHandler{
		Logger:   logger,
		auth:     auth,
		searcher: searcher,
	}
}

// searchRequest is the POST /search body.
type searchRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

// searchResult mirrors business.SearchHit for the wire, adding a URL to the
// matched document's REST /files/{name} endpoint.
type searchResult struct {
	ObjectName string  `json:"objectName"`
	RealName   string  `json:"realName"`
	Text       string  `json:"text"`
	ChunkIndex int     `json:"chunkIndex"`
	Score      float32 `json:"score"`
	URL        string  `json:"url"`
}

type searchResponse struct {
	Query   string         `json:"query"`
	Results []searchResult `json:"results"`
}

// Search embeds the query and returns the caller's nearest chunks. It responds
// 503 when search is not configured, 400 for a bad request, 401 when auth fails.
func (s *SearchHandler) Search(w http.ResponseWriter, r *http.Request) {
	userID, err := s.auth.CallerID(r.Context(), r)
	if err != nil {
		s.Logger.Errorf("failed to fetch userID from identity server: %v", err)
		foundation.ErrorResponse(w, http.StatusUnauthorized,
			errAuthenicationFailed, foundation.InvalidRequest)
		return
	}

	var req searchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Logger.Errorf("failed to decode search request: %v", err)
		foundation.ErrorResponse(w, http.StatusBadRequest,
			errInvalidSearchRequest, foundation.InvalidRequest)
		return
	}

	hits, err := s.searcher.Search(r.Context(), string(userID), req.Query, req.Limit)
	if err != nil {
		s.Logger.Errorf("search failed: %v", err)
		status := http.StatusInternalServerError
		if errors.Is(err, business.ErrSearchNotConfigured) {
			status = http.StatusServiceUnavailable
		}
		foundation.ErrorResponse(w, status, err, foundation.InvalidRequest)
		return
	}

	results := make([]searchResult, 0, len(hits))
	for _, h := range hits {
		results = append(results, searchResult{
			ObjectName: h.ObjectName,
			RealName:   h.RealName,
			Text:       h.Text,
			ChunkIndex: h.ChunkIndex,
			Score:      h.Score,
			URL:        "/files/" + url.PathEscape(h.ObjectName),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(searchResponse{Query: req.Query, Results: results}); err != nil {
		s.Logger.Errorf("failed to encode search response: %v", err)
	}
}
