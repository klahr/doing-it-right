package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~klahr/doing-it-right/dir/app"
	"git.sr.ht/~klahr/doing-it-right/server/hosted"
)

func main() {
	addr := flag.String("addr", "", "server listen address (e.g. :8080) — exposes WebSocket for AI agents")
	headless := flag.Bool("headless", false, "run server only, no TUI (requires -addr)")
	verbose := flag.Bool("v", false, "verbose server logging")
	flag.Parse()

	if *headless && *addr == "" {
		fmt.Fprintln(os.Stderr, "-headless requires -addr")
		os.Exit(1)
	}

	var srv *hosted.Server
	if *addr != "" {
		level := slog.LevelWarn
		if *verbose {
			level = slog.LevelDebug
		}
		log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
		var err error
		srv, err = hosted.StartOn(*addr, log)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to start server on %s: %v\n", *addr, err)
			os.Exit(1)
		}
		defer srv.Stop()
		fmt.Fprintf(os.Stderr, "Server listening on %s (ws://%s/ws)\n", srv.Addr, srv.Addr)
	}

	if *headless {
		// Block until interrupted
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		<-ctx.Done()
		fmt.Fprintln(os.Stderr, "\nshutting down...")
		return
	}

	var opts []app.Option
	if srv != nil {
		opts = append(opts, app.WithServer(srv))
	}

	p := tea.NewProgram(
		app.New(opts...),
		tea.WithAltScreen(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
