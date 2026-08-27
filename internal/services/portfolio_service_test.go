package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
	"stocky-backend-assignment/internal/repository"
)

func TestGetPortfolioCalculatesFractionalValuation(t *testing.T) {
	service := &PortfolioService{
		repository: &fakePortfolioRepository{
			userExists: true,
			holdingEvents: []models.HoldingEvent{
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r1",
					StockSymbol:   "TCS",
					QuantityDelta: "2.500000",
					OccurredAt:    time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC),
				},
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r2",
					StockSymbol:   "INFOSYS",
					QuantityDelta: "0.125000",
					OccurredAt:    time.Date(2026, 8, 22, 9, 0, 0, 0, time.UTC),
				},
			},
		},
		priceRepository: &fakePriceReader{
			bySymbol: map[string]*models.StockPrice{
				"TCS":     {Price: "1057.0000"},
				"INFOSYS": {Price: "1520.0000"},
			},
			byDate: map[string]*models.StockPrice{},
			errs:   map[string]error{},
		},
		staleAfter: 2 * time.Hour,
	}

	portfolio, err := service.GetPortfolio(
		context.Background(),
		"00000000-0000-0000-0000-000000000001",
		time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("expected portfolio lookup to succeed, got %v", err)
	}

	if portfolio.ValuationStatus != valuationStatusAvailable {
		t.Fatalf("expected available valuation, got %s", portfolio.ValuationStatus)
	}

	if portfolio.TotalINR == nil || *portfolio.TotalINR != "2832.5000" {
		t.Fatalf("expected total INR 2832.5000, got %v", portfolio.TotalINR)
	}
}

func TestGetPortfolioMarksMissingOrStalePricesUnavailable(t *testing.T) {
	service := &PortfolioService{
		repository: &fakePortfolioRepository{
			userExists: true,
			holdingEvents: []models.HoldingEvent{
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r1",
					StockSymbol:   "TCS",
					QuantityDelta: "1.000000",
					OccurredAt:    time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC),
				},
			},
		},
		priceRepository: &fakePriceReader{
			bySymbol: map[string]*models.StockPrice{},
			byDate:   map[string]*models.StockPrice{},
			errs: map[string]error{
				"TCS": repository.ErrPriceStale,
			},
		},
		staleAfter: 2 * time.Hour,
	}

	portfolio, err := service.GetPortfolio(
		context.Background(),
		"00000000-0000-0000-0000-000000000001",
		time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("expected portfolio lookup to succeed with unavailable valuation, got %v", err)
	}

	if portfolio.ValuationStatus != valuationStatusUnavailable {
		t.Fatalf("expected unavailable valuation, got %s", portfolio.ValuationStatus)
	}

	if portfolio.TotalINR != nil {
		t.Fatalf("expected total INR to be nil when valuation is unavailable, got %v", *portfolio.TotalINR)
	}
}

func TestGetHistoricalINRUsesEndOfDayHoldingsAcrossDays(t *testing.T) {
	service := &PortfolioService{
		repository: &fakePortfolioRepository{
			userExists: true,
			holdingEvents: []models.HoldingEvent{
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r1",
					StockSymbol:   "TCS",
					QuantityDelta: "1.500000",
					OccurredAt:    time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
				},
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r2",
					StockSymbol:   "INFOSYS",
					QuantityDelta: "2.000000",
					OccurredAt:    time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC),
				},
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r3",
					StockSymbol:   "TCS",
					QuantityDelta: "1.000000",
					OccurredAt:    time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC),
				},
			},
			firstActivity: time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
			hasActivity:   true,
		},
		priceRepository: &fakePriceReader{
			bySymbol: map[string]*models.StockPrice{},
			byDate: map[string]*models.StockPrice{
				"TCS|2026-08-20":     {Price: "1000.0000"},
				"TCS|2026-08-21":     {Price: "1000.0000"},
				"TCS|2026-08-22":     {Price: "1000.0000"},
				"TCS|2026-08-23":     {Price: "1000.0000"},
				"TCS|2026-08-24":     {Price: "1000.0000"},
				"TCS|2026-08-25":     {Price: "1000.0000"},
				"TCS|2026-08-26":     {Price: "1000.0000"},
				"INFOSYS|2026-08-22": {Price: "1500.0000"},
				"INFOSYS|2026-08-23": {Price: "1500.0000"},
				"INFOSYS|2026-08-24": {Price: "1500.0000"},
				"INFOSYS|2026-08-25": {Price: "1500.0000"},
				"INFOSYS|2026-08-26": {Price: "1500.0000"},
			},
			errs: map[string]error{},
		},
		staleAfter: 2 * time.Hour,
	}

	history, err := service.GetHistoricalINR(
		context.Background(),
		"00000000-0000-0000-0000-000000000001",
		time.Date(2026, 8, 27, 12, 0, 0, 0, time.FixedZone("IST", 19800)),
	)
	if err != nil {
		t.Fatalf("expected historical valuation to succeed, got %v", err)
	}

	if len(history) != 7 {
		t.Fatalf("expected 7 historical entries from 2026-08-20 to 2026-08-26, got %d", len(history))
	}

	if history[0].INRValue == nil || *history[0].INRValue != "1500.0000" {
		t.Fatalf("expected 2026-08-20 valuation 1500.0000, got %v", history[0].INRValue)
	}

	last := history[len(history)-1]
	if last.Date != "2026-08-26" || last.INRValue == nil || *last.INRValue != "5500.0000" {
		t.Fatalf("expected 2026-08-26 valuation 5500.0000, got %+v", last)
	}
}

func TestGetHistoricalINRHandlesMissingPriceForDay(t *testing.T) {
	service := &PortfolioService{
		repository: &fakePortfolioRepository{
			userExists: true,
			holdingEvents: []models.HoldingEvent{
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r1",
					StockSymbol:   "TCS",
					QuantityDelta: "1.000000",
					OccurredAt:    time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
				},
			},
			firstActivity: time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
			hasActivity:   true,
		},
		priceRepository: &fakePriceReader{
			bySymbol: map[string]*models.StockPrice{},
			byDate: map[string]*models.StockPrice{
				"TCS|2026-08-20": {Price: "1000.0000"},
			},
			errs: map[string]error{
				"TCS|2026-08-21": repository.ErrPriceNotFound,
			},
		},
		staleAfter: 2 * time.Hour,
	}

	history, err := service.GetHistoricalINR(
		context.Background(),
		"00000000-0000-0000-0000-000000000001",
		time.Date(2026, 8, 22, 12, 0, 0, 0, time.FixedZone("IST", 19800)),
	)
	if err != nil {
		t.Fatalf("expected historical valuation to return unavailable entries, got %v", err)
	}

	if len(history) != 2 {
		t.Fatalf("expected 2 historical entries, got %d", len(history))
	}

	if history[1].ValuationStatus != valuationStatusUnavailable {
		t.Fatalf("expected second day to be unavailable, got %s", history[1].ValuationStatus)
	}
}

func TestGetHistoricalINRUsesHistoricalPriceStaleIsIgnored(t *testing.T) {
	service := &PortfolioService{
		repository: &fakePortfolioRepository{
			userExists: true,
			holdingEvents: []models.HoldingEvent{
				{
					ReferenceType: "REWARD",
					ReferenceID:   "r1",
					StockSymbol:   "TCS",
					QuantityDelta: "1.000000",
					OccurredAt:    time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
				},
			},
			firstActivity: time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
			hasActivity:   true,
		},
		priceRepository: &fakePriceReader{
			bySymbol: map[string]*models.StockPrice{},
			byDate: map[string]*models.StockPrice{
				"TCS|2026-08-20": {Price: "1000.0000"}, // Fake returns this without checking stale
			},
			errs: map[string]error{},
		},
		staleAfter: 2 * time.Hour,
	}

	history, err := service.GetHistoricalINR(
		context.Background(),
		"00000000-0000-0000-0000-000000000001",
		time.Date(2026, 8, 22, 12, 0, 0, 0, time.FixedZone("IST", 19800)),
	)
	if err != nil {
		t.Fatalf("expected historical valuation to succeed, got %v", err)
	}

	if len(history) != 2 {
		t.Fatalf("expected 2 historical entries, got %d", len(history))
	}

	if history[0].ValuationStatus != valuationStatusAvailable {
		t.Fatalf("expected historical day to be available even if stale")
	}
}

func TestProjectHoldingsAppliesSplitMergerAndDelisting(t *testing.T) {
	target := "XYZ"
	holdings, err := projectHoldingsAsOf(
		[]models.HoldingEvent{
			{
				ReferenceType: "REWARD",
				ReferenceID:   "r1",
				StockSymbol:   "ABC",
				QuantityDelta: "10.000000",
				OccurredAt:    time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
			},
		},
		[]models.CorporateAction{
			{
				ActionType:       "SPLIT",
				StockSymbol:      "ABC",
				RatioNumerator:   "2.000000",
				RatioDenominator: "1.000000",
				EffectiveAt:      time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC),
			},
			{
				ActionType:       "MERGER",
				StockSymbol:      "ABC",
				TargetSymbol:     &target,
				RatioNumerator:   "1.000000",
				RatioDenominator: "2.000000",
				EffectiveAt:      time.Date(2026, 8, 22, 0, 0, 0, 0, time.UTC),
			},
			{
				ActionType:       "DELISTING",
				StockSymbol:      "XYZ",
				RatioNumerator:   "1.000000",
				RatioDenominator: "1.000000",
				EffectiveAt:      time.Date(2026, 8, 23, 0, 0, 0, 0, time.UTC),
			},
		},
		time.Date(2026, 8, 24, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("expected projection to succeed, got %v", err)
	}

	quantity := holdings["XYZ"]
	if !quantity.Equal(decimal.RequireFromString("10.000000")) {
		t.Fatalf("expected merged holding of 10 XYZ, got %s", quantity)
	}
}

func TestPortfolioServiceValidatesUnknownUser(t *testing.T) {
	service := &PortfolioService{
		repository: &fakePortfolioRepository{userExists: false},
		priceRepository: &fakePriceReader{
			bySymbol: map[string]*models.StockPrice{},
			byDate:   map[string]*models.StockPrice{},
			errs:     map[string]error{},
		},
		staleAfter: 2 * time.Hour,
	}

	_, err := service.GetPortfolio(context.Background(), "00000000-0000-0000-0000-000000000001", time.Now())
	if !errors.Is(err, ErrUserDoesNotExist) {
		t.Fatalf("expected ErrUserDoesNotExist, got %v", err)
	}
}
