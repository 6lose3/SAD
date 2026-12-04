package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/server"
)

func main() {
	checkHealth := flag.Bool("healthcheck", false, "check local service health")
	keyName := flag.String("key-create", "", "create an internal service key")
	revoke := flag.String("key-revoke", "", "revoke an internal service key by ID")
	clientRevoke := flag.String("oauth-client-revoke", "", "remove an OAuth client and revoke its grants")
	keyTTL := flag.Duration("key-ttl", 0, "optional lifetime for a new service key")
	flag.Parse()
	addr := env("MCP_ADDR", "0.0.0.0:3100")
	if *checkHealth {
		healthcheck(addr)
		return
	}
	store, err := auth.Open(env("MCP_AUTH_DB", "/data/auth.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	if *keyName != "" {
		var expires *time.Time
		if *keyTTL < 0 {
			log.Fatal("key-ttl must be non-negative")
		}
		if *keyTTL > 0 {
			at := time.Now().Add(*keyTTL)
			expires = &at
		}
		id, key, err := store.CreateKey(*keyName, expires)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("id=%s\nkey=%s\n", id, key)
		return
	}
	if *revoke != "" {
		if err := store.RevokeKey(*revoke); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *clientRevoke != "" {
		if err := store.RevokeClient(*clientRevoke); err != nil {
			log.Fatal(err)
		}
		return
	}
	if key := os.Getenv("MCP_SERVICE_KEY"); key != "" {
		if err := store.ImportKey("be", key); err != nil {
			log.Fatal(err)
		}
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	service := server.New(server.Config{PublicOrigin: publicOrigin(), Auth: store, BackendURL: os.Getenv("BE_URL"), ServiceKey: os.Getenv("MCP_SERVICE_KEY")}, logger)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go service.Cleanup(ctx)
	if err := serve(addr, service.Handler(), logger); err != nil {
		log.Fatal(err)
	}
}
