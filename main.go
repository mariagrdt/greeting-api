package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
)

func hello(w http.ResponseWriter, r *http.Request) {
	firstname := r.URL.Query().Get("firstname")
	lastname := r.URL.Query().Get("lastname")

	if firstname == "" || lastname == "" {
		http.Error(w, "400 Bad Request: firstname and lastname are required", http.StatusBadRequest)
		return
	}
	fmt.Fprintf(w, "Hello %s %s\n", firstname, lastname)
}

func healthz(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "ok\n")
}

func main() {
	handler := slog.NewJSONHandler(os.Stdout, nil) // How and where: JSON, on stdout
	logger := slog.New(handler)                    // the logger, built on this handler
	slog.SetDefault(logger)                        // used everywhere (slog.Info, slog.Error)

	http.HandleFunc("/hello", hello)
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
