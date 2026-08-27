package models

import "time"

type TodayStockReward struct {
	StockSymbol string `json:"stock_symbol"`
	Quantity    string `json:"quantity"`
}

type HistoricalINR struct {
	Date              string  `json:"date"`
	INRValue          *string `json:"inr_value,omitempty"`
	ValuationStatus   string  `json:"valuation_status"`
	UnavailableReason *string `json:"unavailable_reason,omitempty"`
}

type PortfolioHolding struct {
	StockSymbol       string  `json:"stock_symbol"`
	Quantity          string  `json:"quantity"`
	Price             *string `json:"price,omitempty"`
	INRValue          *string `json:"inr_value,omitempty"`
	ValuationStatus   string  `json:"valuation_status"`
	UnavailableReason *string `json:"unavailable_reason,omitempty"`
}

type Portfolio struct {
	UserID            string             `json:"user_id"`
	Holdings          []PortfolioHolding `json:"holdings"`
	TotalINR          *string            `json:"total_inr,omitempty"`
	ValuationStatus   string             `json:"valuation_status"`
	UnavailableReason *string            `json:"unavailable_reason,omitempty"`
}

type Stats struct {
	UserID            string             `json:"user_id"`
	TodayShares       []TodayStockReward `json:"today_shares"`
	CurrentPortfolio  *string            `json:"current_portfolio_inr,omitempty"`
	ValuationStatus   string             `json:"valuation_status"`
	UnavailableReason *string            `json:"unavailable_reason,omitempty"`
}

type StockPrice struct {
	ID          string    `json:"id"`
	StockSymbol string    `json:"stock_symbol"`
	Price       string    `json:"price"`
	PriceTime   time.Time `json:"price_time"`
	FetchedAt   time.Time `json:"fetched_at"`
	IsStale     bool      `json:"is_stale"`
}

type HoldingEvent struct {
	ReferenceType string    `json:"reference_type"`
	ReferenceID   string    `json:"reference_id"`
	StockSymbol   string    `json:"stock_symbol"`
	QuantityDelta string    `json:"quantity_delta"`
	OccurredAt    time.Time `json:"occurred_at"`
}
