package main

import (
	"log"
	"net/http"
	"os"

	"github.com/candide/sap/internal/server"
)

func main() {
	addr := server.ListenAddr()
	handler := server.NewRouter()

	log.Printf("sap-api-server listening on %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	}
}
