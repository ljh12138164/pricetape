package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"pricetape/internal/api"
	"pricetape/internal/config"
	"pricetape/internal/connectors"
	"pricetape/internal/db"
	"pricetape/internal/domain"
	"pricetape/internal/scheduler"
	"pricetape/internal/submit"
	"pricetape/internal/verify"
)

type appBackend struct {
	store     db.Repository
	verifier  *verify.Verifier
	submitter *submit.Service
}

func (b *appBackend) Ping(ctx context.Context) error { return b.store.Ping(ctx) }
func (b *appBackend) ListProducts(ctx context.Context) ([]domain.ProductSummary, error) {
	return b.store.ListProducts(ctx)
}
func (b *appBackend) ListProductOffers(ctx context.Context, q api.OfferQuery) ([]domain.Offer, error) {
	return b.store.ListProductOffers(ctx, db.OfferFilter{
		ProductSlug:    q.ProductSlug,
		DeliveryType:   q.DeliveryType,
		Platform:       q.Platform,
		InStockOnly:    q.InStockOnly,
		IncludeAnomaly: q.IncludeAnomaly,
		Query:          q.Query,
		Sort:           q.Sort,
		Limit:          q.Limit,
		AfterID:        q.AfterID,
		Compact:        q.Compact,
	})
}
func (b *appBackend) GetOffer(ctx context.Context, id int64) (*domain.Offer, error) {
	return b.store.GetOffer(ctx, id)
}
func (b *appBackend) GetOfferHistory(ctx context.Context, offerID int64, days int) ([]domain.HistoryPoint, error) {
	return b.store.GetOfferHistory(ctx, offerID, days)
}
func (b *appBackend) ListRecentFeedEvents(ctx context.Context, limit int) ([]domain.FeedEvent, error) {
	return b.store.ListRecentFeedEvents(ctx, limit)
}
func (b *appBackend) VerifyOffer(ctx context.Context, offerID int64) (*domain.VerifyResult, error) {
	return b.verifier.VerifyOffer(ctx, offerID)
}
func (b *appBackend) GetFXInfo(ctx context.Context) (domain.FXInfo, error) {
	return b.store.GetFXInfo(ctx)
}
func (b *appBackend) CountEnabledShops(ctx context.Context) (int, error) {
	return b.store.CountEnabledShops(ctx)
}
func (b *appBackend) SubmitShop(ctx context.Context, req domain.SubmissionRequest, clientIP string) (domain.SubmissionResult, error) {
	return b.submitter.Submit(ctx, req, clientIP)
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cmd == "discover" {
		if err := runDiscovery(ctx, cfg.Catalog.Sources, os.Args[2:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "discovery failed:", err)
			os.Exit(1)
		}
		return
	}

	store, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("open db failed", "err", err)
		os.Exit(1)
	}
	defer store.Close()

	if err := store.Migrate(ctx, "./migrations"); err != nil {
		logger.Error("migrate failed", "err", err)
		os.Exit(1)
	}
	if err := store.SyncCatalog(ctx, cfg.Catalog); err != nil {
		logger.Error("sync catalog failed", "err", err)
		os.Exit(1)
	}

	if cmd == "migrate" {
		logger.Info("migrations and catalog sync complete")
		return
	}

	client := connectors.NewSafeClient(scheduler.ShopTimeout)
	client.ConfigureRelay(cfg.CFRelayURL, cfg.CFRelaySecret, cfg.Catalog.Sources)
	reg := connectors.NewRegistry(client, cfg.Catalog.Sources...)
	sched := scheduler.New(store, reg, scheduler.Options{
		TickInterval: cfg.SchedulerTick,
		HotInterval:  cfg.HotInterval,
		WarmInterval: cfg.WarmInterval,
		ColdInterval: cfg.ColdInterval,
		FXFetcher: func(ctx context.Context) (float64, string, error) {
			return connectors.FetchUSDCNY(ctx, client)
		},
	}, logger)

	if cmd == "collect" {
		okCount, errCount := sched.RunAllOnce(ctx)
		if products, err := store.ListProducts(ctx); err != nil {
			logger.Warn("read catalog totals failed", "err", err)
		} else {
			var offers, inStock, anomalies int
			for _, p := range products {
				offers += p.OfferCount
				inStock += p.InStockCount
				anomalies += p.AnomalyCount
			}
			logger = logger.With("catalog_offers", offers, "normal_in_stock", inStock, "anomalies", anomalies)
		}
		logger.Info("collect pass complete", "ok", okCount, "errors", errCount)
		if okCount == 0 && errCount > 0 {
			os.Exit(1)
		}
		return
	}

	var bgWG sync.WaitGroup
	if cfg.SchedulerEnabled {
		bgWG.Add(1)
		go func() {
			defer bgWG.Done()
			sched.Run(ctx)
		}()
	}

	verifier := verify.New(store, reg, cfg.VerifyCooldown, cfg.VerifyTimeout)
	submitter := submit.New(store, connectors.NewDirectClient(15*time.Second), cfg.WarmInterval, cfg.ColdInterval)
	srv := api.NewServer(&appBackend{store: store, verifier: verifier, submitter: submitter}, cfg.PublicSiteURL, cfg.VerifyRateLimitPerMin)
	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	logger.Info("pricetape API listening", "addr", cfg.HTTPAddr)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server error", "err", err)
		stop()
		bgWG.Wait()
		os.Exit(1)
	}
	bgWG.Wait()
}
