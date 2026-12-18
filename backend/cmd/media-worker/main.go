// Command media-worker scans uploaded videos with ClamAV, transcodes clean
// ones to HLS with FFmpeg and reports each result to core-api through
// JetStream (ADR 0015). It holds no database credentials.
//
//	media-worker              run
//	media-worker healthcheck  exit 0 if the running worker is healthy
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/benjipro-bayou/loop-media/backend/internal/media"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/config"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/secrets"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/telemetry"
	"github.com/benjipro-bayou/loop-media/backend/internal/safety"
)

func main() {
	slog.SetDefault(slog.New(telemetry.TraceLogHandler{Handler: slog.NewJSONHandler(os.Stdout, nil)}))
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("media-worker stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg, err := config.LoadMediaWorker()
	if err != nil {
		return err
	}
	stopTracing, err := telemetry.SetupTracing(ctx, "media-worker")
	if err != nil {
		return err
	}
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = stopTracing(sctx)
	}()
	ak, err := secrets.ReadFile(cfg.S3AccessKeyFile)
	if err != nil {
		return err
	}
	sk, err := secrets.ReadFile(cfg.S3SecretKeyFile)
	if err != nil {
		return err
	}
	objects, err := storage.NewMinIO(storage.MinIOConfig{Endpoint: cfg.S3Endpoint, Secure: cfg.S3Secure, AccessKey: ak, SecretKey: sk, Region: cfg.S3Region})
	if err != nil {
		return err
	}
	pass, err := secrets.ReadFile(cfg.NATSPassFile)
	if err != nil {
		return err
	}
	opts := []nats.Option{nats.Name("media-worker"), nats.UserInfo(cfg.NATSUser, pass), nats.MaxReconnects(-1)}
	if cfg.NATSCAFile != "" {
		opts = append(opts, nats.RootCAs(cfg.NATSCAFile))
	}
	nc, err := nats.Connect(cfg.NATSURL, opts...)
	if err != nil {
		return err
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	// core-api creates the stream; wait for it rather than racing it.
	for {
		if _, err := js.Stream(ctx, events.Stream); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}

	w := &media.Worker{
		Store:      objects,
		Scanner:    media.Clamd{Addr: cfg.ClamdAddr},
		Transcoder: media.FFmpeg{FFmpegPath: cfg.FFmpegPath, FFprobePath: cfg.FFprobePath},
		Publish:    media.JetStreamPublisher(js),
		Buckets:    media.Buckets{Quarantine: cfg.QuarantineBucket, Media: cfg.MediaBucket, Originals: cfg.OriginalsBucket, Restricted: cfg.RestrictedBucket},
		WorkDir:    cfg.WorkDir,
		JobTimeout: cfg.JobTimeout,
	}
	if cfg.HashListFile != "" {
		list, err := loadHashList(cfg.HashListFile)
		if err != nil {
			return err
		}
		w.HashList = list
		slog.Info("hash list loaded", "hashes", list.Len())
	} else {
		slog.Warn("no hash list configured; uploads are not matched against known abuse material (ADR 0054)")
	}

	if cfg.ClassifierURL != "" {
		w.Classifier = safety.HTTPClassifier{URL: cfg.ClassifierURL}
		slog.Info("visual classifier on", "url", cfg.ClassifierURL)
	} else {
		slog.Warn("no visual classifier configured; uploads are not scored (ADR 0057)")
	}

	var consuming atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) {
		if !consuming.Load() || !nc.IsConnected() {
			rw.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{Addr: cfg.HealthAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("health server", "err", err)
		}
	}()
	defer srv.Close()

	consuming.Store(true)
	slog.Info("media-worker consuming", "subjects", media.Subjects)
	err = events.Consume(ctx, js, "media-worker", media.Subjects, w.Handle)
	if errors.Is(err, events.ErrStopped) {
		return nil
	}
	return err
}

func healthcheck() int {
	_, port, err := net.SplitHostPort(envOr("LOOP_HEALTH_ADDR", ":8080"))
	if err != nil {
		return 1
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return 1
	}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return 1
	}
	return 0
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// loadHashList reads the hash list file (ADR 0054).
func loadHashList(path string) (*safety.List, error) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G304 -- operator-configured file
	if err != nil {
		return nil, fmt.Errorf("hash list: %w", err)
	}
	defer f.Close()
	return safety.ParseList(f)
}
