package rest

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/riyadennis/ingestion-service/business"
	"github.com/riyadennis/ingestion-service/foundation"
	"github.com/sirupsen/logrus"
)

var (
	errInvalidFile         = errors.New("invalid file in the request")
	errFetchingFile        = errors.New("error fetching file")
	errAuthenicationFailed = errors.New("failed to authenticate the user")
)

type UploadHandler struct {
	Uploader *business.BucketUpload
	Logger   *logrus.Logger
	auth     *business.Authenticator
	// indexer embeds uploaded files for content search. May be nil when search
	// is not configured; IndexAsync is a safe no-op on a nil *Indexer.
	indexer *business.Indexer
}

func NewUploader(logger *logrus.Logger, bu *business.BucketUpload, auth *business.Authenticator,
	indexer *business.Indexer) *UploadHandler {
	return &UploadHandler{
		Uploader: bu,
		Logger:   logger,
		auth:     auth,
		indexer:  indexer,
	}
}

/*
Upload handles the file upload request
  - File can be uploaded in two ways:
  - 1. multipart/form-data
    Header should contain:
    X-Filename: filename
    Content-Type: image/jpeg, image/png, application/pdf
    body: value file content with key "file"
  - 2. application/octet-stream
    Content-Type: image/jpeg, image/png, application/pdf
    body: file content
*/
func (u *UploadHandler) Upload(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")
	u.Logger.Infof("uploading file content type: %s", contentType)
	var (
		fu  *business.FileUpload
		err error
	)
	if strings.Contains(contentType, "multipart/form-data") {
		fu, err = business.HandleFormData(w, r)
		if err != nil {
			u.Logger.Errorf("failed to upload form data, got error: %v", err)
			foundation.ErrorResponse(w, http.StatusBadRequest,
				errInvalidFile, foundation.InvalidRequest)
			return
		}

	} else {
		fu, err = business.HandleBinaryData(r)
		if err != nil {
			u.Logger.Errorf("failed to handle binary data, got error: %v", err)
			foundation.ErrorResponse(w, http.StatusBadRequest,
				errInvalidFile, foundation.InvalidRequest)
			return
		}
	}
	userID, err := u.auth.CallerID(r.Context(), r)
	if err != nil {
		u.Logger.Errorf("failed to fetch userID from identity server: %v", err)
		foundation.ErrorResponse(w, http.StatusUnauthorized,
			errAuthenicationFailed, foundation.InvalidRequest)
		return
	}
	fu.UserID = string(userID)

	objectName, err := fu.Upload(r.Context(), u.Uploader.Storage, u.Uploader.BucketName)
	if err != nil {
		u.Logger.Errorf("failed to read file: %v", err)
		foundation.ErrorResponse(w, http.StatusInternalServerError,
			errFetchingFile, foundation.InvalidRequest)
		return
	}

	// Kick off content indexing off the request path. Safe no-op when search is
	// not configured (indexer is nil).
	u.indexer.IndexAsync(objectName, string(userID))

	_ = foundation.JSONResponse(w, http.StatusOK,
		fmt.Sprintf("file %q uploaded successfully as %q", fu.RealName, objectName), "")
}

/*
Fetch streams a stored object's bytes back to the caller so it can be loaded
directly as a link (e.g. an <img src>). Unlike the GraphQL FetchFile resolver,
which returns metadata as JSON, this writes the raw bytes with the object's
stored Content-Type so a browser renders it in place.

The object name is taken from the {name} path segment. Auth is per-request via
CallerID, matching the Upload handler.
*/
func (u *UploadHandler) Fetch(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if name == "" {
		foundation.ErrorResponse(w, http.StatusBadRequest,
			errInvalidFile, foundation.InvalidRequest)
		return
	}

	if _, err := u.auth.CallerID(r.Context(), r); err != nil {
		u.Logger.Errorf("failed to fetch userID from identity server: %v", err)
		foundation.ErrorResponse(w, http.StatusUnauthorized,
			errAuthenicationFailed, foundation.InvalidRequest)
		return
	}

	fc, err := u.Uploader.Fetch(r.Context(), name)
	if err != nil {
		u.Logger.Errorf("failed to fetch file %q: %v", name, err)
		foundation.ErrorResponse(w, http.StatusNotFound,
			errFetchingFile, foundation.InvalidRequest)
		return
	}

	contentType := fc.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	// Override the router's default "application/json" so the browser renders
	// the object (e.g. an image) rather than treating it as JSON.
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(fc.Size, 10))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(fc.Content)); err != nil {
		u.Logger.Errorf("failed to write file %q to response: %v", name, err)
	}
}
