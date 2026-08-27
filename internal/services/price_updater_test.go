package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"stocky-backend-assignment/internal/models"
)

func TestPriceUpdaterRefreshUsesActiveSymbolsAndMarksStale(t *testing.T) {
	repo := &fakePriceUpdaterRepository{
		activeSymbols: []string{"INFOSYS", "TCS"},
		saveErrs:      map[string]error{},
	}
	provider := &fakePriceGenerator{
		prices: map[string]models.StockPrice{
			"INFOSYS": {StockSymbol: "INFOSYS", Price: "1520.0000", PriceTime: time.Now().UTC()},
			"TCS":     {StockSymbol: "TCS", Price: "1057.0000", PriceTime: time.Now().UTC()},
		},
		errs: map[string]error{},
	}

	updater := NewPriceUpdater(provider, repo, logrus.New(), 2*time.Hour)
	updater.Refresh(context.Background())

	if len(repo.markedBefore) != 1 {
		t.Fatalf("expected stale marking to run once, got %d", len(repo.markedBefore))
	}

	if len(repo.savedPrices) != 2 {
		t.Fatalf("expected 2 prices to be saved, got %d", len(repo.savedPrices))
	}
}

func TestPriceUpdaterContinuesWhenProviderFails(t *testing.T) {
	repo := &fakePriceUpdaterRepository{
		activeSymbols: []string{"INFOSYS", "TCS"},
		saveErrs:      map[string]error{},
	}
	provider := &fakePriceGenerator{
		prices: map[string]models.StockPrice{
			"TCS": {StockSymbol: "TCS", Price: "1057.0000", PriceTime: time.Now().UTC()},
		},
		errs: map[string]error{
			"INFOSYS": errors.New("provider failure"),
		},
	}

	updater := NewPriceUpdater(provider, repo, logrus.New(), 2*time.Hour)
	updater.Refresh(context.Background())

	if len(repo.savedPrices) != 1 || repo.savedPrices[0].StockSymbol != "TCS" {
		t.Fatalf("expected only TCS price to be saved, got %+v", repo.savedPrices)
	}
}
