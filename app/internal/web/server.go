// Package web serves the demo page, its snapshot API and the probe the load
// balancer uses to pick the instance it sends traffic to.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/alexandreroman/temporal-ha-k8s/app"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
)

// NewServer wires the three routes the frontend exposes.
//
// Both behaviours are injected as functions: the snapshot comes from the poll
// loop that already measured it, and the probe reuses that same reading, so
// neither route becomes a second source of truth or extra load on Temporal.
func NewServer(snapshot func() state.Snapshot, serveTraffic func(context.Context) bool) (http.Handler, error) {
	assets, err := fs.Sub(app.Assets, "web")
	if err != nil {
		return nil, fmt.Errorf("root the embedded assets at web/: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeSnapshot(w, snapshot())
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if !serveTraffic(r.Context()) {
			http.Error(w, "standby", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /", http.FileServerFS(assets))
	return mux, nil
}

func writeSnapshot(w http.ResponseWriter, snapshot state.Snapshot) {
	w.Header().Set("Content-Type", "application/json")
	// The page polls once a second and must never be handed a cached state.
	w.Header().Set("Cache-Control", "no-store")

	if err := json.NewEncoder(w).Encode(snapshot); err != nil {
		// The status line is already on the wire, so the only thing left is to
		// record why the body is truncated.
		slog.Error("cannot write the snapshot", "error", err)
	}
}
