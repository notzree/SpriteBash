package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	sprite "spritebash/v2/pkg"
)

func main() {
	_ = godotenv.Load()

	token := os.Getenv("SPRITES_TOKEN")
	if token == "" {
		log.Fatal("SPRITES_TOKEN environment variable is required")
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "localhost:8080"
	}

	ctx := context.Background()

	server, cleanup, err := sprite.NewMCPServer(ctx, token)
	if err != nil {
		log.Fatal(err)
	}
	defer cleanup()

	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return server
	}, nil)

	log.Printf("MCP server listening on http://%s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
