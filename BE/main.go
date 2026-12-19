package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"os"
	"strconv"

	"sad/be/internal/account"
	"sad/be/internal/agent"
	"sad/be/internal/api"
	"sad/be/internal/store"
)

func main() {
	checkHealth := flag.Bool("healthcheck", false, "check local service health")
	flag.Parse()
	addr := env("BE_ADDR", "0.0.0.0:8081")
	if *checkHealth {
		healthcheck(addr)
		return
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("必须设置 DATABASE_URL")
	}
	db, err := store.OpenDatabase(context.Background(), databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	mailer, err := account.NewSMTPMailer(account.SMTPConfig{
		Host: os.Getenv("SMTP_URL"), Port: env("SMTP_PORT", "587"),
		Username: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"),
		From: os.Getenv("SMTP_FROM"), TLSMode: env("SMTP_TLS", "starttls"),
	})
	if err != nil {
		log.Fatal(err)
	}
	imageStore, err := store.NewImages(context.Background(), env("S3_ENDPOINT", "garage:3900"), os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"), env("S3_REGION", "garage"), env("S3_BUCKET", "sad-images"))
	if err != nil {
		log.Fatal(err)
	}
	accounts := account.New(db, mailer)
	state := store.NewWorkspaces(db)
	chats := store.NewConversations(db)
	if err := chats.EnsureConversationSummaries(context.Background()); err != nil {
		log.Fatal(err)
	}
	if err := chats.RecoverInterrupted(context.Background()); err != nil {
		log.Fatal(err)
	}
	modelCfg := agent.Config{MCPURL: env("MCP_URL", "http://localhost:3100/mcp"), ModelURL: os.Getenv("MODEL_BASE_URL"), ModelKey: os.Getenv("MODEL_API_KEY"), ModelName: os.Getenv("MODEL_NAME")}
	if modelCfg.ModelURL == "" || modelCfg.ModelKey == "" || modelCfg.ModelName == "" {
		log.Fatal("必须设置 MODEL_BASE_URL、MODEL_API_KEY 和 MODEL_NAME")
	}
	if value := os.Getenv("MODEL_CONTEXT_TOKENS"); value != "" {
		modelCfg.ContextTokens, err = strconv.Atoi(value)
		if err != nil || modelCfg.ContextTokens <= 0 {
			log.Fatal("MODEL_CONTEXT_TOKENS 必须是正整数")
		}
	}
	runner, err := agent.New(context.Background(), modelCfg)
	if err != nil {
		log.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	server := api.New(api.Config{PublicOrigin: publicOrigin(), ServiceKey: serviceKey(), MCPURL: modelCfg.MCPURL, Images: imageStore}, runner, state, chats, accounts, logger)
	if err := serve(addr, server.Handler(), logger); err != nil {
		log.Fatal(err)
	}
}
