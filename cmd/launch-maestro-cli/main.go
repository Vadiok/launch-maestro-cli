package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	configPath := flag.String("config", "", "Path to YAML configuration file (required)")
	showVersion := flag.Bool("version", false, "Show version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("launch-maestro-cli %s (commit: %s, built: %s)\n", version, commit, date)
		os.Exit(0)
	}

	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "Error: -config flag with path to YAML file is required")
		flag.Usage()
		os.Exit(1)
	}

	log := logger.New()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Error("failed to load config", "error", err, "path", *configPath)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	l := launcher.New(log, cfg)
	if err := l.LaunchAll(ctx); err != nil {
		log.Error("error running commands", "error", err)
		os.Exit(1)
	}

	log.Info("all commands started, shutting down")
}