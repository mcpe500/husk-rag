package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/mcpe500/husk-rag/internal/api"
	"github.com/mcpe500/husk-rag/internal/cli"
	"github.com/mcpe500/husk-rag/internal/config"
	"github.com/mcpe500/husk-rag/internal/engine"
	"github.com/mcpe500/husk-rag/internal/storage"
)

func main() {
	cfg := config.Load()

	// Spec §8 dual-mode: if a subcommand is given, run one-shot CLI mode
	// (single op, JSON to stdout, exit). Otherwise start the HTTP daemon.
	if len(os.Args) > 1 && cli.IsSubcommand(os.Args[1]) {
		os.Exit(runOneShot(os.Args[1:], cfg))
	}

	st, err := storage.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("husk-rag: open store %q: %v", cfg.DBPath, err)
	}
	defer st.Close()

	eng := engine.New(st, engine.Config{
		EmbedDim:      cfg.EmbedDim,
		Theta:         cfg.Theta,
		TopNClusters:  cfg.TopNClusters,
		FlatThreshold: cfg.FlatThreshold,
		RRFK:          cfg.RRFK,
		ChunkMaxSize:  cfg.ChunkMaxSize,
		ChunkOverlap:  cfg.ChunkOverlap,
	})

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           api.NewRouter(eng),
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// graceful shutdown on SIGINT/SIGTERM
	idle := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("husk-rag: graceful shutdown error: %v", err)
		}
		close(idle)
	}()

	log.Printf("husk-rag listening on %s (db=%s, dim=%d, theta=%.2f)", srv.Addr, cfg.DBPath, cfg.EmbedDim, cfg.Theta)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("husk-rag: serve: %v", err)
	}
	<-idle
	log.Println("husk-rag: stopped cleanly")
}

// runOneShot opens a fresh store/engine for a single CLI operation and returns
// the process exit code. It is separated from main so the defer-based daemon
// cleanup does not interfere with the one-shot lifecycle.
func runOneShot(args []string, cfg config.Config) int {
	st, err := storage.Open(cfg.DBPath)
	if err != nil {
		log.Printf("husk-rag: open store %q: %v", cfg.DBPath, err)
		return 1
	}
	defer st.Close()
	eng := engine.New(st, engine.Config{
		EmbedDim:      cfg.EmbedDim,
		Theta:         cfg.Theta,
		TopNClusters:  cfg.TopNClusters,
		FlatThreshold: cfg.FlatThreshold,
		RRFK:          cfg.RRFK,
		ChunkMaxSize:  cfg.ChunkMaxSize,
		ChunkOverlap:  cfg.ChunkOverlap,
	})
	return cli.Run(args, eng, os.Stdout, os.Stderr)
}
