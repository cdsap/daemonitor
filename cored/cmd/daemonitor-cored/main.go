package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/distribution"
	"github.com/cdsap/daemonitor/cored/internal/ipc"
	"github.com/cdsap/daemonitor/cored/internal/remote"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "remote-bridge" {
		if err := runRemoteBridge(); err != nil {
			fmt.Fprintf(os.Stderr, "daemonitor-cored: %v\n", err)
			os.Exit(1)
		}
		return
	}
	cfg := runtimeconfig.Default()
	flag.StringVar(&cfg.SocketPath, "socket", cfg.SocketPath, "Local IPC endpoint (Unix socket path or Windows named pipe)")
	flag.StringVar(&cfg.DBPath, "db", cfg.DBPath, "SQLite database path (defaults to app watcher.db)")
	flag.DurationVar(&cfg.Cadences.ProcessOS, "interval", cfg.Cadences.ProcessOS, "process poll interval")
	flag.DurationVar(&cfg.Cadences.JVMHeapGC, "jvm-heap-interval", cfg.Cadences.JVMHeapGC, "minimum heap/GC probe cadence (dispatched on process scan ticks)")
	flag.DurationVar(&cfg.Cadences.JVMJITCodeCache, "jvm-advanced-interval", cfg.Cadences.JVMJITCodeCache, "minimum JIT/class/code-cache/safepoint probe cadence")
	flag.DurationVar(&cfg.JVMProbeBudget, "jvm-probe-budget", cfg.JVMProbeBudget, "timeout budget per JVM family attempt")
	flag.DurationVar(&cfg.Retention, "retention", cfg.Retention, "sample and build retention window")
	flag.StringVar(&cfg.GradleUserHome, "gradle-user-home", cfg.GradleUserHome, "Gradle user home (default: ~/.gradle)")
	flag.Parse()
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "daemonitor-cored: %v\n", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := app.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemonitor-cored: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "daemonitor-cored %s listening on %s://%s db=%s poll=%s retention=%s\n",
		buildinfo.Version, ipc.Scheme(cfg.SocketPath), cfg.SocketPath, cfg.DBPath, cfg.Cadences.ProcessOS, cfg.Retention)
	if err := srv.Run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "daemonitor-cored: %v\n", err)
		os.Exit(1)
	}
}

func runRemoteBridge() error {
	if distribution.Restricted() {
		return distribution.ErrUnavailable
	}
	cfg := runtimeconfig.Default()
	fs := flag.NewFlagSet("remote-bridge", flag.ContinueOnError)
	fs.StringVar(&cfg.SocketPath, "socket", cfg.SocketPath, "local IPC endpoint")
	fs.StringVar(&cfg.DBPath, "db", cfg.DBPath, "local SQLite database used to pin core identity")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c := client.New(cfg.SocketPath)
	health, err := c.Health(ctx)
	if err != nil {
		return err
	}
	if err := c.Bind(health, cfg.DBPath); err != nil {
		return err
	}
	return remote.Serve(ctx, os.Stdin, os.Stdout, c.Get)
}
