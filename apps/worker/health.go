package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

// newHealthHandler serves the daemon liveness probe. It reports process
// liveness only and must not depend on PostgreSQL or a provider: a probe that
// fails during a downstream outage would restart an otherwise healthy worker.
func newHealthHandler(version string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		httpapi.WriteJSON(w, r, http.StatusOK, httpapi.Health{Status: "ok", Version: version})
	})
	return mux
}

// serveHealth binds synchronously so an invalid address fails startup, then
// shuts the listener down when ctx is cancelled (Vercel sends SIGTERM on
// rollout). It returns only a listen error; a later serve error is logged.
func serveHealth(ctx context.Context, addr, version string, logger *log.Logger) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           newHealthHandler(version),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			logger.Printf("worker health server stopped: %v", err)
		}
	}()
	logger.Printf("worker health listening on %s", addr)
	return nil
}
