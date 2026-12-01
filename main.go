// Command nebula-reach serves the Nebula Reach web game.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nebulareach/internal/server"
	"nebulareach/web"
)

func main() {
	dataDir := envOr("DATA_DIR", "./data")
	addr := ":" + envOr("PORT", "8080")

	store, err := server.NewStore(dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := server.New(store, web.Static())

	stop := make(chan struct{})
	go srv.RunDeadlines(stop)

	httpSrv := &http.Server{Addr: addr, Handler: logRequests(srv), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("Nebula Reach listening on %s (data in %s)", addr, dataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	close(stop)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h.ServeHTTP(w, r)
		if r.URL.Path != "/healthz" {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}
