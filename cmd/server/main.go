package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	transportServer := transport.New(lobby.NewManager(), origin)
	httpServer := &http.Server{Addr: ":" + port, Handler: transportServer.Handler()}
	serverErrors := make(chan error, 1)
	signals, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("Pokey listening on :%s", port)
	go func() {
		serverErrors <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
		return
	case <-signals.Done():
		log.Print("Shutting down Pokey")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	httpShutdown := make(chan error, 1)
	go func() {
		httpShutdown <- httpServer.Shutdown(ctx)
	}()
	if err := transportServer.Shutdown(ctx); err != nil {
		log.Printf("WebSocket shutdown: %v", err)
	}
	if err := <-httpShutdown; err != nil {
		log.Printf("HTTP shutdown: %v", err)
		_ = httpServer.Close()
	}
}
