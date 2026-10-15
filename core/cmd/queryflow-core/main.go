package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/zillalikestocode/queryflow-studio/core/internal/account"
	"github.com/zillalikestocode/queryflow-studio/core/internal/api"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver/postgres"
	"github.com/zillalikestocode/queryflow-studio/core/internal/history"
	"github.com/zillalikestocode/queryflow-studio/core/internal/profiles"
	"github.com/zillalikestocode/queryflow-studio/core/internal/rpc"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
	"github.com/zillalikestocode/queryflow-studio/core/internal/session"
)

func main() {
	log.SetOutput(os.Stderr)

	driver.Register(postgres.New(), "postgres", "postgresql")

	manager := session.NewManager()
	defer manager.CloseAll()

	saved, err := profiles.Open("")
	if err != nil {
		log.Fatalf("saved connections: %v", err)
	}

	past, err := history.Open("")
	if err != nil {
		log.Fatalf("query history: %v", err)
	}
	defer past.Close()

	server := rpc.NewServer()
	vault := secrets.NewKeychain()
	accounts := account.NewManager(account.BaseURL(), account.SupabaseURL(), account.SupabaseAnonKey(), vault)

	api.New(manager, saved, vault, past, accounts).Register(server)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server.Serve(ctx, os.Stdin, os.Stdout); err != nil {
		log.Printf("serve: %v", err)
	}
}
