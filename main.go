package main

import (
	"fmt"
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
	http.HandleFunc("/healthz", healthz) // probes (if the server is healthy, responds 200)
	log.Fatal(http.ListenAndServe(":8080", nil))
}
