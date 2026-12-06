package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func logRequest(r *http.Request, status int, start time.Time) {
	slog.Info("request", "path", r.URL.Path, "status", status, "duration_ms", float64(time.Since(start).Microseconds())/1000)
}

func hello(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	firstname := r.URL.Query().Get("firstname")
	lastname := r.URL.Query().Get("lastname")

	if firstname == "" || lastname == "" {
		http.Error(w, "400 Bad Request: firstname and lastname are required", http.StatusBadRequest)
		logRequest(r, http.StatusBadRequest, start)
		return
	}
	fmt.Fprintf(w, "Hello %s %s\n", firstname, lastname)
	logRequest(r, http.StatusOK, start)
}

// healthz is used by the Kubernetes probes.
// Not logged on purpose: it is called every few seconds.
func healthz(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "ok\n")
}

// notFound handles every unknown route ("/" matches anything not matched
// by a more specific route), so 404s are logged too.
func notFound(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	http.NotFound(w, r)
	logRequest(r, http.StatusNotFound, start)
}

func main() {
	handler := slog.NewJSONHandler(os.Stdout, nil) // How and where: JSON, on stdout
	logger := slog.New(handler)                    // the logger, built on this handler
	slog.SetDefault(logger)                        // used everywhere (slog.Info, slog.Error)

	http.HandleFunc("/hello", hello)
	http.HandleFunc("/", notFound)
	http.HandleFunc("/healthz", healthz) // used by Kubernetes probes: answers 200 when the server is healthy.

	port := os.Getenv("PORT") // Port from the PORT environment variable (set in k8s/deployment.yaml),
	if port == "" {
		port = "8080"
	}
	slog.Info("server starting", "port", port)

	// ListenAndServe runs forever while the server works.
	// It only returns on error (e.g. port already in use): log it in JSON,
	// then exit with code 1 so Kubernetes sees a failure and restarts the container.
	err := http.ListenAndServe(":"+port, nil)
	slog.Error("server stopped", "err", err)
	os.Exit(1)
}
