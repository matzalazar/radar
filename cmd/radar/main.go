package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/matzalazar/radar/config"
	"github.com/matzalazar/radar/internal/core"
	"github.com/matzalazar/radar/internal/sources"
	"github.com/matzalazar/radar/internal/tui"
)

func main() {
	debug := flag.Bool("debug", false, "write logs to ~/.local/share/radar/radar.log")
	flag.Parse()

	if *debug {
		if lp, err := logFilePath(); err == nil {
			if f, err := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
				log.SetOutput(f)
				defer f.Close()
				log.Printf("radar starting — log: %s", lp)
			}
		}
	} else {
		log.SetOutput(io.Discard)
	}

	cfgPath := configPath()

	_, statErr := os.Stat(cfgPath)
	noConfig := os.IsNotExist(statErr)

	cfg, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "radar: load config: %v\n", err)
		os.Exit(1)
	}

	log.Printf("config: %s | db: %s | sources: %d", cfgPath, cfg.General.DBPath, len(cfg.Sources))

	store, err := core.OpenStore(cfg.General.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "radar: open store: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	if err := store.ClearTagsForNonGitHubSources(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "radar: warning: clear legacy tags: %v\n", err)
	}

	srcs, srcErrs := sources.BuildSources(cfg.Sources)
	for _, err := range srcErrs {
		fmt.Fprintf(os.Stderr, "radar: warning: skipping source: %v\n", err)
		log.Printf("skipping source: %v", err)
	}
	for _, src := range srcs {
		log.Printf("source ready: %s (interval: %s)", src.ID(), src.PollInterval())
	}

	scheduler := core.NewScheduler(srcs, store)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	model, err := tui.New(store, scheduler, ctx, noConfig, cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "radar: init tui: %v\n", err)
		os.Exit(1)
	}

	program := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	scheduler.SetProgram(program)
	scheduler.Start(ctx, cfg.General.PollOnStartup)
	defer scheduler.Stop()

	if _, err := program.Run(); err != nil {
		log.Fatalf("radar: program error: %v", err)
	}
}

func logFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".local", "share", "radar")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "radar.log"), nil
}

// configPath returns the path to radar.toml, checking (in order):
//  1. $RADAR_CONFIG env variable
//  2. ./radar.toml in the current directory
//  3. $XDG_CONFIG_HOME/radar/radar.toml
//  4. ~/.config/radar/radar.toml
func configPath() string {
	if p := os.Getenv("RADAR_CONFIG"); p != "" {
		return p
	}
	if _, err := os.Stat("radar.toml"); err == nil {
		return "radar.toml"
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "radar", "radar.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "radar.toml"
	}
	return filepath.Join(home, ".config", "radar", "radar.toml")
}
