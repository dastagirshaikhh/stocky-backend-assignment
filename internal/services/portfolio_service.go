package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
	"stocky-backend-assignment/internal/repository"
)

type portfolioRepository interface {
	GetTodayRewards(context.Context, string, time.Time, time.Time) ([]models.TodayStockReward, error)
	GetHoldings(context.Context, string) ([]models.HoldingEvent, error)
	UserExists(context.Context, string) (bool, error)
	GetHistoricalINR(context.Context, string) (time.Time, bool, error)
	ListCorporateActions(context.Context) ([]models.CorporateAction, error)
}

type priceReader interface {
	GetLatestUsablePrice(context.Context, string, time.Time, time.Duration) (*models.StockPrice, error)
	GetLatestHistoricalPrice(context.Context, string, time.Time) (*models.StockPrice, error)
}

const (
	valuationStatusAvailable   = "available"
	valuationStatusUnavailable = "unavailable"
)

type PortfolioService struct {
	repository      portfolioRepository
	priceRepository priceReader
	staleAfter      time.Duration
}

func NewPortfolioService(
	repository *repository.PortfolioRepository,
	priceRepository *repository.PriceRepository,
	staleAfter time.Duration,
) *PortfolioService {
	return &PortfolioService{
		repository:      repository,
		priceRepository: priceRepository,
		staleAfter:      staleAfter,
	}
}

func (s *PortfolioService) GetTodayRewards(
	ctx context.Context,
	userID string,
	now time.Time,
) ([]models.TodayStockReward, error) {
	normalizedUserID, err := normalizeUserID(userID)
	if err != nil {
		return nil, err
	}

	exists, err := s.repository.UserExists(ctx, normalizedUserID)
	if err != nil {
		return nil, err
	}

	if !exists {
		return nil, ErrUserDoesNotExist
	}

	location := now.Location()

	startOfDay := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0,
		0,
		0,
		0,
		location,
	)
	endOfDay := startOfDay.AddDate(0, 0, 1)

	return s.repository.GetTodayRewards(ctx, normalizedUserID, startOfDay, endOfDay)
}

func (s *PortfolioService) GetPortfolio(
	ctx context.Context,
	userID string,
	now time.Time,
) (*models.Portfolio, error) {
	normalizedUserID, err := normalizeUserID(userID)
	if err != nil {
		return nil, err
	}

	if err := s.ensureUserExists(ctx, normalizedUserID); err != nil {
		return nil, err
	}

	holdings, err := s.calculateHoldings(ctx, normalizedUserID, now)
	if err != nil {
		return nil, err
	}

	projectedSymbols := make([]string, 0, len(holdings))
	for symbol := range holdings {
		projectedSymbols = append(projectedSymbols, symbol)
	}
	sort.Strings(projectedSymbols)

	result := &models.Portfolio{
		UserID:          normalizedUserID,
		Holdings:        make([]models.PortfolioHolding, 0, len(projectedSymbols)),
		ValuationStatus: valuationStatusAvailable,
	}

	total := decimal.Zero

	for _, symbol := range projectedSymbols {
		quantity := holdings[symbol]
		holding := models.PortfolioHolding{
			StockSymbol:     symbol,
			Quantity:        formatQuantity(quantity),
			ValuationStatus: valuationStatusAvailable,
		}

		price, err := s.priceRepository.GetLatestUsablePrice(ctx, symbol, now.UTC(), s.staleAfter)
		if err != nil {
			reason := valuationReasonForPriceError(symbol, err)
			holding.ValuationStatus = valuationStatusUnavailable
			holding.UnavailableReason = &reason
			result.ValuationStatus = valuationStatusUnavailable
			result.UnavailableReason = &reason
			result.Holdings = append(result.Holdings, holding)
			continue
		}

		priceDecimal, err := decimal.NewFromString(price.Price)
		if err != nil {
			return nil, fmt.Errorf("invalid latest price for %s: %w", symbol, err)
		}

		value := quantity.Mul(priceDecimal)
		priceText := formatINR(priceDecimal)
		valueText := formatINR(value)
		holding.Price = &priceText
		holding.INRValue = &valueText
		result.Holdings = append(result.Holdings, holding)
		total = total.Add(value)
	}

	if result.ValuationStatus == valuationStatusAvailable {
		totalText := formatINR(total)
		result.TotalINR = &totalText
	}

	return result, nil
}

func (s *PortfolioService) GetHistoricalINR(
	ctx context.Context,
	userID string,
	now time.Time,
) ([]models.HistoricalINR, error) {
	normalizedUserID, err := normalizeUserID(userID)
	if err != nil {
		return nil, err
	}

	if err := s.ensureUserExists(ctx, normalizedUserID); err != nil {
		return nil, err
	}

	firstActivity, ok, err := s.repository.GetHistoricalINR(ctx, normalizedUserID)
	if err != nil {
		return nil, err
	}

	if !ok {
		return []models.HistoricalINR{}, nil
	}

	events, actions, err := s.loadProjectionInputs(ctx, normalizedUserID)
	if err != nil {
		return nil, err
	}

	location := now.Location()
	firstDate := time.Date(
		firstActivity.In(location).Year(),
		firstActivity.In(location).Month(),
		firstActivity.In(location).Day(),
		0,
		0,
		0,
		0,
		location,
	)
	startOfToday := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0,
		0,
		0,
		0,
		location,
	)

	history := make([]models.HistoricalINR, 0)

	for day := firstDate; day.Before(startOfToday); day = day.AddDate(0, 0, 1) {
		endOfDay := day.AddDate(0, 0, 1).Add(-time.Nanosecond)
		dateLabel := day.Format("2006-01-02")

		projectedHoldings, err := projectHoldingsAsOf(events, actions, endOfDay.UTC())
		if err != nil {
			return nil, err
		}

		entry := models.HistoricalINR{
			Date:            dateLabel,
			ValuationStatus: valuationStatusAvailable,
		}

		total := decimal.Zero
		available := true

		for symbol, quantity := range projectedHoldings {
			price, err := s.priceRepository.GetLatestHistoricalPrice(ctx, symbol, endOfDay.UTC())
			if err != nil {
				reason := valuationReasonForPriceError(symbol, err)
				entry.ValuationStatus = valuationStatusUnavailable
				entry.UnavailableReason = &reason
				available = false
				break
			}

			priceDecimal, err := decimal.NewFromString(price.Price)
			if err != nil {
				return nil, fmt.Errorf("invalid historical price for %s: %w", symbol, err)
			}

			total = total.Add(quantity.Mul(priceDecimal))
		}

		if available {
			valueText := formatINR(total)
			entry.INRValue = &valueText
		}

		history = append(history, entry)
	}

	return history, nil
}

func (s *PortfolioService) GetStats(
	ctx context.Context,
	userID string,
	now time.Time,
) (*models.Stats, error) {
	todayShares, err := s.GetTodayRewards(ctx, userID, now)
	if err != nil {
		return nil, err
	}

	portfolio, err := s.GetPortfolio(ctx, userID, now)
	if err != nil {
		return nil, err
	}

	return &models.Stats{
		UserID:            portfolio.UserID,
		TodayShares:       todayShares,
		CurrentPortfolio:  portfolio.TotalINR,
		ValuationStatus:   portfolio.ValuationStatus,
		UnavailableReason: portfolio.UnavailableReason,
	}, nil
}

func (s *PortfolioService) ensureUserExists(
	ctx context.Context,
	userID string,
) error {
	exists, err := s.repository.UserExists(ctx, userID)
	if err != nil {
		return err
	}

	if !exists {
		return ErrUserDoesNotExist
	}

	return nil
}

func (s *PortfolioService) loadProjectionInputs(
	ctx context.Context,
	userID string,
) ([]models.HoldingEvent, []models.CorporateAction, error) {
	events, err := s.repository.GetHoldings(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	actions, err := s.repository.ListCorporateActions(ctx)
	if err != nil {
		return nil, nil, err
	}

	return events, actions, nil
}

func (s *PortfolioService) calculateHoldings(
	ctx context.Context,
	userID string,
	asOf time.Time,
) (map[string]decimal.Decimal, error) {
	events, actions, err := s.loadProjectionInputs(ctx, userID)
	if err != nil {
		return nil, err
	}

	return projectHoldingsAsOf(events, actions, asOf.UTC())
}

func valuationReasonForPriceError(stockSymbol string, err error) string {
	switch {
	case errors.Is(err, repository.ErrPriceNotFound):
		return fmt.Sprintf("no historical price snapshot is available for %s", stockSymbol)
	case errors.Is(err, repository.ErrPriceStale):
		return fmt.Sprintf("latest price for %s is stale", stockSymbol)
	default:
		return fmt.Sprintf("price is unavailable for %s", stockSymbol)
	}
}
