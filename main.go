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

func main() {
	http.HandleFunc("/hello", hello)
	log.Fatal(http.ListenAndServe(":8080", nil))
}
