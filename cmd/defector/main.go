package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	_ "time/tzdata"

	"defector/web"
)

var (
	version = "dev"
	commit  = "local"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: defector <serve|healthcheck|db|admin|migrate>")
		os.Exit(2)
	}

	switch os.Args[1] {
	case "serve":
		if err := runServe(logger); err != nil {
			logger.Error("server exited with error", "err", err)
			os.Exit(1)
		}
	case "healthcheck":
		if err := runHealthcheck(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "subcommand %q not yet implemented in Day-1 scaffold\n", os.Args[1])
		os.Exit(2)
	}
}

func runServe(logger *slog.Logger) error {
	internalAddr := envOr("HTTP_INTERNAL_ADDR", ":8080")
	webhookAddr := envOr("HTTP_WEBHOOK_ADDR", ":8081")

	internalMux := http.NewServeMux()
	internalMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	internalMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	internalMux.HandleFunc("GET /api/v1/config", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"version":              version,
			"auth_providers":       []string{"bitbucket"},
			"max_attachment_bytes": 26214400,
		})
	})
	internalMux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":   "about:blank",
			"title":  "Not Found",
			"status": http.StatusNotFound,
			"code":   "NOT_FOUND",
		})
	})
	internalMux.Handle("/", spaHandler(web.DistFS()))

	cop := http.NewCrossOriginProtection()
	internalSrv := &http.Server{
		Addr:              internalAddr,
		Handler:           cop.Handler(internalMux),
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      0,
	}

	webhookMux := http.NewServeMux()
	webhookMux.HandleFunc("GET /webhooks/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	webhookSrv := &http.Server{
		Addr:              webhookAddr,
		Handler:           webhookMux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 2)
	go func() {
		logger.Info("internal listener started", "addr", internalAddr, "version", version, "commit", commit)
		if err := internalSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	go func() {
		logger.Info("webhook listener started", "addr", webhookAddr)
		if err := webhookSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = webhookSrv.Shutdown(shutdownCtx)
		return internalSrv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func runHealthcheck(args []string) error {
	fsFlags := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	target := fsFlags.String("url", "http://127.0.0.1:8080/healthz", "health endpoint URL")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(*target)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func spaHandler(dist fs.FS) http.Handler {
	if dist == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("Defector API running in dev mode (no embedded web UI)."))
		})
	}
	fileServer := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean != "" {
			if info, err := fs.Stat(dist, clean); err == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob:; frame-ancestors 'none'; object-src 'none'")
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		fileServer.ServeHTTP(w, r2)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func envOr(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
