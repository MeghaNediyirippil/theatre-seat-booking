package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"seatbooking/internal/apperr"
)

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// errorBody is the shape of every error response:
// {"error": {"code": "SEATS_UNAVAILABLE", "message": "...", "details": {...}}}
type errorBody struct {
	Error errorPayload `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

// writeError sends an *apperr.Error with its own status; anything else is an
// unexpected failure, which is logged and hidden behind a generic 500.
func writeError(w http.ResponseWriter, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		writeJSON(w, appErr.Status, errorBody{Error: errorPayload{
			Code: appErr.Code, Message: appErr.Message, Details: appErr.Details,
		}})
		return
	}
	log.Printf("internal error: %v", err)
	writeInternalError(w)
}

func writeInternalError(w http.ResponseWriter) {
	writeJSON(w, http.StatusInternalServerError, errorBody{Error: errorPayload{
		Code: "INTERNAL_ERROR", Message: "Something went wrong on our side. Please try again.",
	}})
}

// decodeJSON reads a JSON body of at most 64 KiB into dst.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperr.Validation("Request body must be valid JSON.")
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("Invalid id in URL.")
	}
	return id, nil
}
