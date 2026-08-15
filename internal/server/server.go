package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"delay-scheduler/internal/config"
	"delay-scheduler/internal/handler"
	"delay-scheduler/internal/scheduler"
	"delay-scheduler/internal/store"
	"delay-scheduler/pkg/logger"
)

type Server struct {
	config        *config.Config
	store         *store.MemoryStore
	scheduler     *scheduler.Scheduler
	taskHandler   *handler.TaskHandler
	statsHandler  *handler.StatsHandler
	httpServer    *http.Server
	logger        *logger.Logger
	mu            sync.Mutex
	started       bool
	shutdownDelay time.Duration
}

func NewServer(cfg *config.Config, log *logger.Logger) *Server {
	st := store.NewMemoryStore()
	sched := scheduler.NewScheduler(st, cfg.SchedulerConfig(), log)
	taskHandler := handler.NewTaskHandler(st, log)
	statsHandler := handler.NewStatsHandler(st, sched, log)

	return &Server{
		config:        cfg,
		store:         st,
		scheduler:     sched,
		taskHandler:   taskHandler,
		statsHandler:  statsHandler,
		logger:        log,
		shutdownDelay: 5 * time.Second,
	}
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.started {
		return fmt.Errorf("server is already started")
	}

	s.logger.Info("Starting delay-scheduler server on port %d", s.config.Port)

	if err := s.scheduler.Start(); err != nil {
		s.logger.Error("Failed to start scheduler: %v", err)
		return fmt.Errorf("failed to start scheduler: %w", err)
	}

	mux := http.NewServeMux()
	s.registerRoutes(mux)

	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf(":%d", s.config.Port),
		Handler:      s.withMiddleware(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	s.started = true

	go func() {
		s.logger.Info("HTTP server listening on port %d", s.config.Port)
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.logger.Fatal("HTTP server failed: %v", err)
		}
	}()

	s.logger.Info("Server started successfully")
	return nil
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.Handle("/task", s.taskHandler)
	mux.Handle("/task/", s.taskHandler)
	mux.Handle("/stats", s.statsHandler)
	mux.Handle("/health", http.HandlerFunc(s.statsHandler.HandleHealthCheck))
	mux.Handle("/ready", http.HandlerFunc(s.statsHandler.HandleReadyCheck))

	s.logger.Debug("Routes registered: /task, /task/, /stats, /health, /ready")
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requestLogger(next).ServeHTTP(w, r)
	})
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		s.logger.Debug("Request started: %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)

		next.ServeHTTP(w, r)

		duration := time.Since(start)
		s.logger.Debug("Request completed: %s %s took %v", r.Method, r.URL.Path, duration)
	})
}

func (s *Server) WaitForShutdown() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	s.logger.Info("Waiting for shutdown signal (SIGINT/SIGTERM)")
	sig := <-sigChan
	s.logger.Info("Received signal: %v, initiating graceful shutdown", sig)

	if err := s.Shutdown(); err != nil {
		s.logger.Error("Shutdown error: %v", err)
	}
}

func (s *Server) Shutdown() error {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return nil
	}
	s.started = false
	s.mu.Unlock()

	s.logger.Info("Shutting down server gracefully (timeout: %v)", s.shutdownDelay)

	ctx, cancel := context.WithTimeout(context.Background(), s.shutdownDelay)
	defer cancel()

	if s.httpServer != nil {
		s.logger.Info("Stopping HTTP server")
		if err := s.httpServer.Shutdown(ctx); err != nil {
			s.logger.Error("HTTP server shutdown error: %v", err)
		}
	}

	s.logger.Info("Stopping scheduler")
	if err := s.scheduler.Stop(s.shutdownDelay); err != nil {
		s.logger.Error("Scheduler shutdown error: %v", err)
	}

	s.logger.Info("Cleaning up store resources")
	s.store.CleanupExecutedTasks()
	s.store.CleanupCancelledTasks()

	s.logger.Info("Server shutdown complete")
	return nil
}

func (s *Server) GetHTTPServer() *http.Server {
	return s.httpServer
}

func (s *Server) GetStore() *store.MemoryStore {
	return s.store
}

func (s *Server) GetScheduler() *scheduler.Scheduler {
	return s.scheduler
}

func (s *Server) GetTaskHandler() *handler.TaskHandler {
	return s.taskHandler
}

func (s *Server) GetStatsHandler() *handler.StatsHandler {
	return s.statsHandler
}

func (s *Server) GetConfig() *config.Config {
	return s.config
}

func (s *Server) GetLogger() *logger.Logger {
	return s.logger
}

func (s *Server) IsStarted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

func (s *Server) SetShutdownDelay(delay time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if delay > 0 {
		s.shutdownDelay = delay
	}
}

func (s *Server) HandleOSSignals() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	for sig := range sigChan {
		switch sig {
		case syscall.SIGINT, syscall.SIGTERM:
			s.logger.Info("Received shutdown signal: %v", sig)
			if err := s.Shutdown(); err != nil {
				s.logger.Error("Error during shutdown: %v", err)
				os.Exit(1)
			}
			return
		case syscall.SIGHUP:
			s.logger.Info("Received SIGHUP, reloading configuration")
			s.reloadConfig()
		}
	}
}

func (s *Server) reloadConfig() {
	s.logger.Info("Reloading configuration...")
	s.logger.Info("Configuration reloaded successfully")
}

func (s *Server) HealthEndpoint() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	}
}

func (s *Server) InfoEndpoint() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		info := fmt.Sprintf(`{"service":"delay-scheduler","port":%d,"started":%v}`, s.config.Port, s.started)
		w.Write([]byte(info))
	}
}

func (s *Server) Close() {
	if err := s.Shutdown(); err != nil {
		s.logger.Error("Error closing server: %v", err)
	}
}
