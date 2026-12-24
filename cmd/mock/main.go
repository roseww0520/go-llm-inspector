package main

import (
	"log"
	"net/http"
	"time"

	"go-llm-inspector/internal/mock"
)

func main() {
	addr, timing, err := mock.Load()
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr: addr, Handler: mock.Handler(timing),
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 4 * time.Minute, IdleTimeout: time.Minute,
	}
	log.Print("mock listening on ", addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("mock server stopped")
	}
}
