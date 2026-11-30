// File errors.go holds the error codes of RFC-0009 §6, the JSON error body of §4.2 and the helpers that write JSON responses.

package httpapi

import (
	"encoding/json"
	"net/http"
)

// Error codes of RFC-0009 §6. A response with an error carries one of them in {"error":{"code":...}}.
const (
	codeUnauthorized        = "unauthorized"
	codeBusy                = "busy"
	codeRateLimited         = "rate_limited"
	codeInvalidRecipe       = "invalid_recipe"
	codeInvalidWindow       = "invalid_window"
	codeNotFound            = "not_found"
	codeNotReady            = "not_ready"
	codeExporterUnavailable = "exporter_unavailable"
	// codeInvalidCompare answers a comparison that cannot be made: the session compared with itself, or a reference that is not a valid
	// report (400), or one above 8 MiB (413). It is not in RFC-0009 §6 yet; it is recorded in RFC-0009 §10.1 (BE-F4-001).
	codeInvalidCompare = "invalid_compare"
	// codeMethodNotAllowed and codeInternal are not in RFC-0009 §6 yet; they are recorded as a gap in the delivery of BE-F2-002.
	codeMethodNotAllowed = "method_not_allowed"
	codeInternal         = "internal"
)

// apiError is the inner object of the error body: a stable code for the caller and a message for a person.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errorBody is the error body of RFC-0009 §4.2: {"error":{"code":"busy","message":"…"}}.
type errorBody struct {
	Error apiError `json:"error"`
}

// writeError writes the error body with status and the code and message given, as application/json.
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorBody{Error: apiError{Code: code, Message: msg}})
}

// writeJSON writes v as the body of a response with status, as application/json. An encoding failure has no caller to tell, so it
// is dropped after the header is out.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
