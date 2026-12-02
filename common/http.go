package common

import (
	"encoding/json"
	"io"
	"net/http"
	"time"
)

const MaxJSONBodyBytes = 1 << 20

// NewHTTPServer sets connection timeouts without putting a deadline on media transfers.
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}

// DecodeJSONBody reads a single JSON value from a bounded request body.
func DecodeJSONBody(w http.ResponseWriter, r *http.Request, value interface{}) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxJSONBodyBytes))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, value)
}
