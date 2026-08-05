package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Pokey listening on :%s", port)
	if err := http.ListenAndServe(":"+port, http.NewServeMux()); err != nil {
		log.Fatal(err)
	}
}
