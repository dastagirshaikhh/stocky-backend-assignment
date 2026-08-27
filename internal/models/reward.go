package models

import "time"

type Reward struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	StockSymbol    string    `json:"stock_symbol"`
	Quantity       string    `json:"quantity"`
	RewardedAt     time.Time `json:"rewarded_at"`
	IdempotencyKey string    `json:"idempotency_key"`
	RequestHash    string    `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
}

type RewardAdjustment struct {
	ID                   string    `json:"id"`
	RewardID             string    `json:"reward_id"`
	UserID               string    `json:"user_id"`
	OriginalStockSymbol  string    `json:"original_stock_symbol"`
	EffectiveStockSymbol string    `json:"effective_stock_symbol"`
	OriginalQuantity     string    `json:"original_quantity"`
	EffectiveQuantity    string    `json:"effective_quantity"`
	AdjustedAt           time.Time `json:"adjusted_at"`
	IdempotencyKey       string    `json:"idempotency_key"`
	RequestHash          string    `json:"-"`
	Reason               string    `json:"reason"`
	CreatedAt            time.Time `json:"created_at"`
}

type CreateRewardRequest struct {
	UserID         string    `json:"user_id" binding:"required"`
	StockSymbol    string    `json:"stock_symbol" binding:"required"`
	Quantity       string    `json:"quantity" binding:"required"`
	RewardedAt     time.Time `json:"rewarded_at" binding:"required"`
	IdempotencyKey string    `json:"idempotency_key" binding:"required"`
}

type CreateRewardAdjustmentRequest struct {
	RewardID       string    `json:"reward_id" binding:"required"`
	Quantity       string    `json:"quantity" binding:"required"`
	AdjustedAt     time.Time `json:"adjusted_at" binding:"required"`
	IdempotencyKey string    `json:"idempotency_key" binding:"required"`
	Reason         string    `json:"reason" binding:"required"`
}
