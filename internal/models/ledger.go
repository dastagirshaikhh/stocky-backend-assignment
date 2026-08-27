package models

import "time"

type LedgerTransaction struct {
	ID            string    `json:"id"`
	ReferenceType string    `json:"reference_type"`
	ReferenceID   string    `json:"reference_id"`
	CreatedAt     time.Time `json:"created_at"`
}

type LedgerEntry struct {
	ID            string         `json:"id"`
	TransactionID string         `json:"transaction_id"`
	Account       string         `json:"account"`
	EntryType     string         `json:"entry_type"`
	UserID        *string        `json:"user_id,omitempty"`
	StockSymbol   *string        `json:"stock_symbol,omitempty"`
	Quantity      *string        `json:"quantity,omitempty"`
	INRAmount     *string        `json:"inr_amount,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}
