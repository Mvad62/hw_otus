package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/app"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/logger"
	internalhttp "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/server/http"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
	sqlstorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/sql"
)

var configFile string

func init() {
	flag.StringVar(&configFile, "config", "./configs/config.yaml", "Path to configuration file")
}

func main() {
	flag.Parse()

	if flag.NArg() > 0 && flag.Arg(0) == "version" {
		printVersion()
		return
	}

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

	store, closeStore, err := initStorage(context.Background(), logg, cfg.Storage)
	if err != nil {
		_ = logg.Close()
		return err
	}

	calendar := app.New(logg, store)
	server := internalhttp.NewServer(logg, calendar, cfg.HTTP.Address())
	server.RegisterOnStop(func(ctx context.Context) error { return closeStore(ctx) })
	server.RegisterOnStop(func(context.Context) error { return logg.Close() })

	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()

	logg.Info("calendar is running", "config", configFile, "driver", cfg.Storage.Driver)

	if err := server.Start(ctx); err != nil {
		return fmt.Errorf("failed to start http server: %w", err)
	}
	return nil
}

// initStorage выбирает конкретную реализацию хранилища на основании конфига
// и возвращает хук закрытия, освобождающий ресурсы при остановке.
func initStorage(
	ctx context.Context,
	logg *logger.Logger,
	cfg StorageConf,
) (storage.Storage, func(context.Context) error, error) {
	switch cfg.Driver {
	case "memory":
		logg.Info("storage: in-memory")
		return memorystorage.New(), func(context.Context) error { return nil }, nil
	case "sql":
		logg.Info("storage: sql")
		store := sqlstorage.New(cfg.SQL.DSN)
		if err := store.Connect(ctx); err != nil {
			return nil, nil, fmt.Errorf("connect sql storage: %w", err)
		}
		return store, store.Close, nil
	default:
		return nil, nil, fmt.Errorf("unsupported storage driver %q", cfg.Driver)
	}
}
