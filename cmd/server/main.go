package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"delay-scheduler/internal/config"
	"delay-scheduler/internal/server"
	"delay-scheduler/pkg/logger"
)

func main() {
	log := logger.NewLogger(os.Stdout, logger.LevelInfo)
	log.Info("Initializing delay-scheduler service")

	cfg, err := config.LoadConfigFromEnv()
	if err != nil {
		log.Fatal("Failed to load configuration: %v", err)
	}

	log.Info("Configuration loaded: %s", cfg.String())

	if cfg.EnableDebug {
		log.EnableDebug()
		log.Debug("Debug mode enabled")
	}

	setLogLevel(log, cfg.LogLevel)

	if err := validateRuntime(cfg, log); err != nil {
		log.Fatal("Runtime validation failed: %v", err)
	}

	srv := server.NewServer(cfg, log)
	srv.SetShutdownDelay(cfg.ShutdownTimeout)

	if err := srv.Start(); err != nil {
		log.Fatal("Failed to start server: %v", err)
	}

	printBanner(cfg)

	runStartupChecks(srv, log)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)

	sig := <-sigChan
	log.Info("Received signal: %v", sig)

	log.Info("Initiating graceful shutdown (timeout: %v)...", cfg.ShutdownTimeout)

	if err := srv.Shutdown(); err != nil {
		log.Error("Graceful shutdown error: %v", err)
		time.Sleep(100 * time.Millisecond)
		os.Exit(1)
	}

	log.Info("Delay-scheduler service stopped successfully")
	os.Exit(0)
}

func validateRuntime(cfg *config.Config, log *logger.Logger) error {
	if cfg.Port < 1024 {
		log.Warn("Using privileged port %d, may require elevated privileges", cfg.Port)
	}

	if cfg.ShutdownTimeout < 2*time.Second {
		log.Warn("Shutdown timeout %v is very short, consider increasing", cfg.ShutdownTimeout)
	}

	if cfg.MaxWorkers > 100 {
		log.Warn("High worker count: %d, may consume significant memory", cfg.MaxWorkers)
	}

	log.Info("Runtime validation passed")
	return nil
}

func runStartupChecks(srv *server.Server, log *logger.Logger) {
	log.Info("Running startup health checks...")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_ = ctx

	if !srv.IsStarted() {
		log.Error("Server failed to start")
		return
	}

	store := srv.GetStore()
	if store == nil {
		log.Error("Store is nil after server start")
		return
	}

	scheduler := srv.GetScheduler()
	if scheduler == nil {
		log.Error("Scheduler is nil after server start")
		return
	}

	log.Info("Startup checks passed: server, store, and scheduler are ready")
}

func setLogLevel(log *logger.Logger, level string) {
	switch strings.ToLower(level) {
	case "debug":
		log.SetLevel(logger.LevelDebug)
	case "info":
		log.SetLevel(logger.LevelInfo)
	case "warn", "warning":
		log.SetLevel(logger.LevelWarn)
	case "error":
		log.SetLevel(logger.LevelError)
	default:
		log.SetLevel(logger.LevelInfo)
	}
}

func printBanner(cfg *config.Config) {
	banner := `
============================================
  Delay Task Scheduler v%s
============================================
  Address:       %s
  Port:          %d
  Log Level:     %s
  Scan Interval: %v
  Max Workers:   %d
  Queue Size:    %d
  History Max:   %d
  Shutdown:      %v
============================================
  Endpoints:
    POST   /task       - Create a new delayed task
    GET    /task/{id}  - Query task status
    DELETE /task/{id}  - Cancel a pending task
    GET    /stats      - Get service statistics
    GET    /health     - Health check
    GET    /ready      - Readiness check
============================================
  PID: %d
  Started: %s
============================================
`
	fmt.Printf(banner,
		cfg.Version,
		cfg.Host,
		cfg.Port,
		cfg.LogLevel,
		cfg.ScanInterval,
		cfg.MaxWorkers,
		cfg.QueueSize,
		cfg.MaxHistorySize,
		cfg.ShutdownTimeout,
		os.Getpid(),
		time.Now().Format(time.RFC3339),
	)
}

func parsePortFromArgs(args []string) int {
	for i, arg := range args {
		if arg == "--port" && i+1 < len(args) {
			port, err := strconv.Atoi(args[i+1])
			if err == nil && port > 0 && port <= 65535 {
				return port
			}
		}
		if strings.HasPrefix(arg, "--port=") {
			port, err := strconv.Atoi(strings.TrimPrefix(arg, "--port="))
			if err == nil && port > 0 && port <= 65535 {
				return port
			}
		}
	}
	return 0
}

func init() {
	log := logger.Default()
	log.Info("Delay scheduler initializing...")
}
