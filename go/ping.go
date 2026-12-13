package main

import (
	"encoding/json"
	"net/http"
	"time"
)

// Response is the unified JSON envelope returned by every HTTP API.
type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// PingCodeOK is the business code returned by a healthy ping.
const PingCodeOK = 0

// writeJSON writes resp as JSON with the given HTTP status.
func writeJSON(w http.ResponseWriter, status int, resp Response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

// PingHandler serves a simple liveness check. It always answers with JSON
// that contains the code and message fields.
func PingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSON(w, http.StatusMethodNotAllowed, Response{
			Code:    http.StatusMethodNotAllowed,
			Message: "method not allowed: only GET and HEAD are supported",
		})
		return
	}

	writeJSON(w, http.StatusOK, Response{
		Code:    PingCodeOK,
		Message: "pong",
	})
}

// RegisterPing mounts the ping endpoint on mux.
func RegisterPing(mux *http.ServeMux) {
	mux.HandleFunc("/ping", PingHandler)
}

// NewPingServer builds an http.Server that exposes only the ping endpoint.
func NewPingServer(addr string) *http.Server {
	mux := http.NewServeMux()
	RegisterPing(mux)

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
