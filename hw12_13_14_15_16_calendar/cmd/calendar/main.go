package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/app"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/logger"
	internalgrpc "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/server/grpc"
	internalhttp "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/server/http"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage"
	memorystorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/memory"
	sqlstorage "github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/storage/sql"
)

// cleanupTimeout — время, данное на освобождение ресурсов после остановки
// обоих серверов.
const cleanupTimeout = 3 * time.Second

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
	httpSrv := internalhttp.NewServer(logg, calendar, cfg.HTTP.Address())
	grpcSrv := internalgrpc.NewServer(logg, calendar, cfg.GRPC.Address())

	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()

	logg.Info("calendar is running",
		"config", configFile,
		"driver", cfg.Storage.Driver,
		"http", cfg.HTTP.Address(),
		"grpc", cfg.GRPC.Address(),
	)

	// Оба сервера живут в одной группе: падение одного останавливает второй.
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error { return httpSrv.Start(groupCtx) })
	group.Go(func() error { return grpcSrv.Start(groupCtx) })
	serverErr := group.Wait()

	// Хранилище и логгер общие для обоих серверов, поэтому закрываем их тут,
	// после полной остановки.
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cleanupCancel()

	if err := closeStore(cleanupCtx); err != nil {
		logg.Error("failed to close storage", "err", err)
	}
	if err := logg.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to close logger: %v\n", err)
	}

	if serverErr != nil {
		return fmt.Errorf("calendar servers stopped: %w", serverErr)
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
