package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/logger"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/queue/rabbitmq"
	"github.com/fixme_my_friend/hw12_13_14_15_calendar/internal/sender"
)

var configFile string

func init() {
	flag.StringVar(&configFile, "config", "./configs/sender_config.yaml", "Path to configuration file")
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

	cons, err := rabbitmq.New(ctx, queue.Config{
		URL:        cfg.Queue.URL,
		Exchange:   cfg.Queue.Exchange,
		Queue:      cfg.Queue.Queue,
		RoutingKey: cfg.Queue.RoutingKey,
	}, logg)
	if err != nil {
		_ = logg.Close()
		return err
	}

	logg.Info("calendar_sender is running",
		"config", configFile,
		"exchange", cfg.Queue.Exchange,
		"queue", cfg.Queue.Queue,
	)

	snd := sender.New(cons, logg)
	runErr := snd.Run(ctx)

	if err := cons.Close(); err != nil {
		logg.Error("failed to close queue consumer", "err", err)
	}
	if err := logg.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to close logger: %v\n", err)
	}
	return runErr
}
