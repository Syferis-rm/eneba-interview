// Package httpx holds small HTTP helpers shared by every handler, so all
// endpoints answer in the same JSON shape.
package httpx

import (
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"
)

// JSON writes v as a JSON response with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Headers are already sent, so all we can do is log it.
		slog.Error("encode json response", "err", err)
	}
}

// ErrorBody is the single error format the frontend has to understand:
//
//	{"error": {"code": "not_found", "message": "product not found"}}
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`    // stable, machine-readable
	Message string `json:"message"` // human-readable, safe to show
}

// Error writes a JSON error. Never pass internal error text as message;
// log it and send something generic instead.
func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, ErrorBody{Error: ErrorDetail{Code: code, Message: message}})
}

// NotFound is used as the router's fallback so unknown /api paths get a
// JSON 404 instead of a plain-text one.
func NotFound(w http.ResponseWriter, _ *http.Request) {
	Error(w, http.StatusNotFound, "not_found", "resource not found")
}

// DecodeJSON reads a small JSON request body into v. It writes the error
// response itself and returns false if the body is unusable.
//
// Only application/json is accepted, and that matters for CSRF: a plain
// HTML form on another site can only send form-encoded or text bodies,
// never application/json, so it can't drive a state-changing endpoint.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		Error(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "send a JSON body")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return false
	}
	return true
}
