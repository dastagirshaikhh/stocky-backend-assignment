package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"stocky-backend-assignment/internal/models"
)

type LedgerRepository struct{}

func NewLedgerRepository() *LedgerRepository {
	return &LedgerRepository{}
}

func (r *LedgerRepository) CreateTransaction(
	ctx context.Context,
	tx pgx.Tx,
	transaction models.LedgerTransaction,
) error {
	query := `
		INSERT INTO ledger_transactions (
			id,
			reference_type,
			reference_id
		)
		VALUES ($1, $2, $3)
	`

	_, err := tx.Exec(
		ctx,
		query,
		transaction.ID,
		transaction.ReferenceType,
		transaction.ReferenceID,
	)

	if err != nil {
		return fmt.Errorf("failed to create ledger transaction: %w", err)
	}

	return nil
}

func (r *LedgerRepository) CreateEntry(
	ctx context.Context,
	tx pgx.Tx,
	entry models.LedgerEntry,
) error {
	var metadata []byte

	if entry.Metadata != nil {
		var err error

		metadata, err = json.Marshal(entry.Metadata)
		if err != nil {
			return fmt.Errorf("failed to marshal ledger metadata: %w", err)
		}
	}

	query := `
		INSERT INTO ledger_entries (
			id,
			transaction_id,
			account,
			entry_type,
			user_id,
			stock_symbol,
			quantity,
			inr_amount,
			metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err := tx.Exec(
		ctx,
		query,
		entry.ID,
		entry.TransactionID,
		entry.Account,
		entry.EntryType,
		entry.UserID,
		entry.StockSymbol,
		entry.Quantity,
		entry.INRAmount,
		metadata,
	)

	if err != nil {
		return fmt.Errorf("failed to create ledger entry: %w", err)
	}

	return nil
}
