package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"

	"netris-rematch/internal/game"
	"netris-rematch/internal/ui"
)

func run() error {
	var opt ui.Options
	var err error
	opt.ConfigPath, err = ui.ConfigPath()
	if err != nil {
		return fmt.Errorf("locate preferences: %w", err)
	}
	flag.BoolVar(&opt.Compat, "compat", false, "use the original Netris protocol and rules (no next-piece preview)")
	flag.BoolVar(&opt.Host, "w", false, "host a two-player network match")
	flag.StringVar(&opt.Connect, "c", "", "join a host (hostname or IP, optionally :port)")
	flag.StringVar(&opt.Port, "p", "9284", "TCP port for network play")
	flag.StringVar(&opt.Name, "name", "Player", "name shown to the opponent")
	flag.Int64Var(&opt.Seed, "s", time.Now().UnixNano(), "random seed for repeatable games")
	flag.Float64Var(&opt.Interval, "i", game.DefaultInterval, "seconds between gravity steps")
	flag.BoolVar(&opt.DropMode, "D", false, "keep dropping after sliding off a cliff")
	flag.BoolVar(&opt.ASCII, "ascii", false, "use ASCII borders and blocks")
	flag.BoolVar(&opt.Mono, "C", false, "use monochrome graphics")
	flag.StringVar(&opt.Theme, "theme", "", "theme: b5 (default), b2, b3, a, d, f; overrides saved choice")
	flag.StringVar(&opt.Keys, "k", "", "remap original Netris keys (supports ^ control notation)")
	rules := flag.Bool("R", false, "print the rules and exit")
	flag.BoolVar(&opt.Demo, "demo", false, "show a static terminal preview")
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "s" {
			opt.SeedSet = true
		}
	})
	if *rules {
		fmt.Println("Netris Rematch — a Go TUI rewrite of Netris 0.52\n\nClear complete rows and avoid a blocked next-piece spawn.\nClearing 2 / 3 / 4 rows sends 1 / 2 / 4 junk rows to the opponent.\nEach junk batch shares one empty column. Last survivor wins.\nSolo has no score or automatic acceleration. F reduces the interval by 20%.\nDrop does not lock immediately; you can slide before the next gravity tick.\nNetris Rematch adds a next-piece preview, ghost outline, and agreed rematches.")
		return nil
	}
	if math.IsNaN(opt.Interval) || math.IsInf(opt.Interval, 0) || opt.Interval < 1.0/120 || opt.Interval > 60 {
		return fmt.Errorf("-i must be between 0.008334 and 60 seconds")
	}
	port, err := strconv.Atoi(opt.Port)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("-p must be between 1 and 65535")
	}
	if opt.Host && opt.Connect != "" {
		return fmt.Errorf("choose either -w or -c")
	}
	screen, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	if err = screen.Init(); err != nil {
		return fmt.Errorf("initialize terminal: %w", err)
	}
	defer screen.Fini()
	screen.EnableMouse(tcell.MouseButtonEvents)
	screen.EnablePaste()
	screen.HideCursor()
	screen.SetTitle("Netris Rematch · networked blocks")
	app, err := ui.New(screen, opt)
	if err != nil {
		return err
	}
	defer app.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return app.Run(ctx)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "netris-rematch:", err)
		os.Exit(1)
	}
}
