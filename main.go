package main

import (
	"fmt"
	"os"
	"log"
	"net/http"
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
	http.HandleFunc("/hello", hello)
	http.HandleFunc("/healthz", healthz) // used by Kubernetes probes: answers 200 when the server is healthy.

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(http.ListenAndServe(":" + port, nil))
}
