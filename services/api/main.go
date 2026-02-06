package main

import (
	"encoding/json"
	"log"
	"net/http"
)

type Endpoint struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func registerEndpoint(w http.ResponseWriter, r *http.Request) {
	var e Endpoint
	err := json.NewDecoder(r.Body).Decode(&e)
	if err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	log.Println("Registered endpoint:", e.URL)
	w.WriteHeader(http.StatusCreated)
}

func main() {
	http.HandleFunc("/register", registerEndpoint)
	log.Println("API running on :8080")
	http.ListenAndServe(":8080", nil)
}
