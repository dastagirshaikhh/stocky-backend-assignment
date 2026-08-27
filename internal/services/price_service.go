package services

import (
	"context"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
)

type PriceService struct{}

func NewPriceService() *PriceService {
	return &PriceService{}
}

func (p *PriceService) GetPrice(
	ctx context.Context,
	stockSymbol string,
) (decimal.Decimal, error) {
	if stockSymbol == "" {
		return decimal.Zero, fmt.Errorf("stock symbol is required")
	}

	return mockPriceForSymbol(stockSymbol), nil
}

func (p *PriceService) GeneratePrice(
	ctx context.Context,
	stockSymbol string,
) (models.StockPrice, error) {
	price, err := p.GetPrice(ctx, stockSymbol)
	if err != nil {
		return models.StockPrice{}, err
	}

	now := time.Now().UTC()

	return models.StockPrice{
		ID:          uuid.New().String(),
		StockSymbol: stockSymbol,
		Price:       price.StringFixed(4),
		PriceTime:   now,
		FetchedAt:   now,
		IsStale:     false,
	}, nil
}

func mockPriceForSymbol(stockSymbol string) decimal.Decimal {
	known := map[string]decimal.Decimal{
		"RELIANCE": decimal.RequireFromString("1450.0000"),
		"TCS":      decimal.RequireFromString("1057.0000"),
		"INFOSYS":  decimal.RequireFromString("1520.0000"),
	}

	if price, ok := known[stockSymbol]; ok {
		return price
	}

	// Deterministic mock for any other ACTIVE symbol discovered from the DB.
	// Avoid randomness so refreshes and tests stay stable.
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(stockSymbol))
	base := 100 + int(hash.Sum32()%4900)
	fraction := int(hash.Sum32()%10000) % 10000

	return decimal.NewFromInt(int64(base)).Add(
		decimal.NewFromInt(int64(fraction)).Div(decimal.NewFromInt(10000)),
	).RoundBank(4)
}
