package services

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"

	"stocky-backend-assignment/internal/models"
)

type priceGenerator interface {
	GeneratePrice(context.Context, string) (models.StockPrice, error)
}

type priceUpdaterRepository interface {
	ListActiveSymbols(context.Context, time.Time) ([]string, error)
	MarkPricesStale(context.Context, time.Time) error
	SavePrice(context.Context, models.StockPrice) error
}

type PriceUpdater struct {
	priceService    priceGenerator
	priceRepository priceUpdaterRepository
	logger          *logrus.Logger
	staleAfter      time.Duration
}

func NewPriceUpdater(
	priceService priceGenerator,
	priceRepository priceUpdaterRepository,
	logger *logrus.Logger,
	staleAfter time.Duration,
) *PriceUpdater {
	return &PriceUpdater{
		priceService:    priceService,
		priceRepository: priceRepository,
		logger:          logger,
		staleAfter:      staleAfter,
	}
}

func (u *PriceUpdater) Refresh(ctx context.Context) {
	now := time.Now().UTC()

	if err := u.priceRepository.MarkPricesStale(
		ctx,
		now.Add(-u.staleAfter),
	); err != nil {
		u.logger.WithError(err).Error("failed to mark stale stock prices")
	}

	symbols, err := u.priceRepository.ListActiveSymbols(ctx, now)
	if err != nil {
		u.logger.WithError(err).Error("failed to list active stocks for price refresh")
		return
	}

	for _, symbol := range symbols {
		select {
		case <-ctx.Done():
			return
		default:
		}

		price, err := u.priceService.GeneratePrice(ctx, symbol)
		if err != nil {
			u.logger.WithError(err).WithField("stock_symbol", symbol).Error("failed to generate stock price")
			continue
		}

		if err := u.priceRepository.SavePrice(ctx, price); err != nil {
			u.logger.WithError(err).WithField("stock_symbol", symbol).Error("failed to save stock price")
		}
	}

	u.logger.WithField("stock_count", len(symbols)).Info("stock prices refreshed")
}

func (u *PriceUpdater) Start(ctx context.Context) {
	u.Refresh(ctx)

	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			u.logger.Info("price updater stopped")
			return
		case <-ticker.C:
			u.Refresh(ctx)
		}
	}
}
