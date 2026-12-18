package main

import (
	"axiom/internal/api"
	"axiom/internal/service"
	"axiom/internal/store"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	data, err := store.Load("data")
	if err != nil {
		log.Fatal(err)
	}
	s, err := service.New(data, "actions_log.jsonl")
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := http.Server{Addr: "127.0.0.1:" + port, Handler: api.New(s), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Axiom listening on http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
