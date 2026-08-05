package main

import (
	"log"
	"net/http"
	"os"

	"pokey/internal/lobby"
	"pokey/internal/transport"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	origin := os.Getenv("FRONTEND_ORIGIN")
	if origin == "" {
		origin = "http://localhost:5173"
	}
	server := transport.New(lobby.NewManager(), origin)
	log.Printf("Pokey listening on :%s", port)
	if err := http.ListenAndServe(":"+port, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
