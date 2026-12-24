package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/logger"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue/rabbitmq"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/scheduler"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
	sqlstorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/sql"
)

// cleanupTimeout is how long resource cleanup may take after shutdown.
const cleanupTimeout = 3 * time.Second

var configFile string

func init() {
	flag.StringVar(&configFile, "config", "./configs/scheduler_config.yaml", "Path to configuration file")
}

func main() {
	flag.Parse()

	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := NewConfig(configFile)
	if err != nil {
		return err
	}

	logg, err := logger.NewWithOutput(cfg.Logger.Level, cfg.Logger.Output)
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()

	store, closeStore, err := initStorage(ctx, logg, cfg.Storage)
	if err != nil {
		_ = logg.Close()
		return err
	}

	pub, err := rabbitmq.New(ctx, queue.Config{
		URL:        cfg.Queue.URL,
		Exchange:   cfg.Queue.Exchange,
		Queue:      cfg.Queue.Queue,
		RoutingKey: cfg.Queue.RoutingKey,
	}, logg)
	if err != nil {
		_ = closeStore(ctx)
		_ = logg.Close()
		return err
	}

	sched := scheduler.New(store, pub, logg, scheduler.Config{
		ScanInterval: cfg.Scheduler.ScanIntervalOr(time.Minute),
		Retain:       cfg.Scheduler.RetainOr(365 * 24 * time.Hour),
	})

	logg.Info("calendar_scheduler is running",
		"config", configFile,
		"scan_interval", cfg.Scheduler.ScanIntervalOr(time.Minute),
		"exchange", cfg.Queue.Exchange,
		"queue", cfg.Queue.Queue,
	)

	runErr := sched.Run(ctx)

	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cleanupCancel()

	if err := pub.Close(); err != nil {
		logg.Error("failed to close queue publisher", "err", err)
	}
	if err := closeStore(cleanupCtx); err != nil {
		logg.Error("failed to close storage", "err", err)
	}
	if err := logg.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to close logger: %v\n", err)
	}
	return runErr
}

func initStorage(
	ctx context.Context,
	logg *logger.Logger,
	cfg StorageConf,
) (storage.Storage, func(context.Context) error, error) {
	// The scheduler always talks to the shared calendar database.
	logg.Info("storage: sql")
	store := sqlstorage.New(cfg.SQL.DSN)
	if err := store.Connect(ctx); err != nil {
		return nil, nil, fmt.Errorf("connect sql storage: %w", err)
	}
	return store, store.Close, nil
}
