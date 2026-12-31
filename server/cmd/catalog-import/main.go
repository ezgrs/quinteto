package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ezgrs/quinteto/server/internal/adapters"
)

func main() {
	path := flag.String("catalog", "../content/catalog.json", "arquivo do catálogo para a carga inicial")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	created, err := importCatalog(ctx, *path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if created {
		fmt.Println("Catálogo inicial importado no Postgres.")
	} else {
		fmt.Println("O mesmo catálogo já está importado no Postgres.")
	}
}

func importCatalog(ctx context.Context, path string) (bool, error) {
	databaseURL, err := adapters.DatabaseURL()
	if err != nil {
		return false, err
	}
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("abrir arquivo do catálogo: %w", err)
	}
	defer file.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return adapters.ImportPostgresCatalog(ctx, databaseURL, file)
}
