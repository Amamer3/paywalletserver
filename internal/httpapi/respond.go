package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"paywallet/internal/apperr"
)

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, err error) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		body := map[string]any{"error": ae.Message}
		if ae.Code != "" {
			body["code"] = ae.Code
		}
		WriteJSON(w, ae.Status, body)
		return
	}
	log.Printf("internal error: %v", err)
	WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
}

func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}
