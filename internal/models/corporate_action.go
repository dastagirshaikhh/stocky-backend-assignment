package models

import "time"

type Stock struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type CorporateAction struct {
	ID               string         `json:"id"`
	ActionType       string         `json:"action_type"`
	StockSymbol      string         `json:"stock_symbol"`
	TargetSymbol     *string        `json:"target_symbol,omitempty"`
	RatioNumerator   string         `json:"ratio_numerator"`
	RatioDenominator string         `json:"ratio_denominator"`
	EffectiveAt      time.Time      `json:"effective_at"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
}
