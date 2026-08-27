package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stocky-backend-assignment/internal/models"
)

var ErrPriceNotFound = errors.New("stock price not found")
var ErrPriceStale = errors.New("stock price is stale")

type PriceRepository struct {
	db *pgxpool.Pool
}

func NewPriceRepository(db *pgxpool.Pool) *PriceRepository {
	return &PriceRepository{
		db: db,
	}
}

func (r *PriceRepository) SavePrice(
	ctx context.Context,
	price models.StockPrice,
) error {
	query := `
		INSERT INTO stock_prices (
			id,
			stock_symbol,
			price,
			price_time,
			fetched_at,
			is_stale
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (stock_symbol, price_time)
		DO NOTHING
	`

	_, err := r.db.Exec(
		ctx,
		query,
		price.ID,
		price.StockSymbol,
		price.Price,
		price.PriceTime,
		price.FetchedAt,
		price.IsStale,
	)
	if err != nil {
		return fmt.Errorf("failed to save stock price: %w", err)
	}

	return nil
}

func (r *PriceRepository) GetLatestPrice(
	ctx context.Context,
	stockSymbol string,
) (*models.StockPrice, error) {
	query := `
		SELECT
			id,
			stock_symbol,
			price,
			price_time,
			fetched_at,
			is_stale
		FROM stock_prices
		WHERE stock_symbol = $1
		ORDER BY price_time DESC
		LIMIT 1
	`

	var price models.StockPrice

	err := r.db.QueryRow(
		ctx,
		query,
		stockSymbol,
	).Scan(
		&price.ID,
		&price.StockSymbol,
		&price.Price,
		&price.PriceTime,
		&price.FetchedAt,
		&price.IsStale,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPriceNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"failed to get latest price for %s: %w",
			stockSymbol,
			err,
		)
	}

	return &price, nil
}

func (r *PriceRepository) GetLatestUsablePrice(
	ctx context.Context,
	stockSymbol string,
	asOf time.Time,
	staleAfter time.Duration,
) (*models.StockPrice, error) {
	query := `
		SELECT
			id,
			stock_symbol,
			price,
			price_time,
			fetched_at,
			is_stale
		FROM stock_prices
		WHERE stock_symbol = $1
		  AND price_time <= $2
		ORDER BY price_time DESC
		LIMIT 1
	`

	var price models.StockPrice

	err := r.db.QueryRow(
		ctx,
		query,
		stockSymbol,
		asOf,
	).Scan(
		&price.ID,
		&price.StockSymbol,
		&price.Price,
		&price.PriceTime,
		&price.FetchedAt,
		&price.IsStale,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPriceNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"failed to get usable price for %s: %w",
			stockSymbol,
			err,
		)
	}

	if price.IsStale || asOf.Sub(price.PriceTime) > staleAfter {
		return nil, ErrPriceStale
	}

	return &price, nil
}

// GetLatestHistoricalPrice returns the latest snapshot at or before asOf.
// Unlike GetLatestUsablePrice, it ignores the live is_stale flag and freshness
// window so end-of-day historical valuation can still use older snapshots that
// the hourly updater has marked stale for current-market use.
func (r *PriceRepository) GetLatestHistoricalPrice(
	ctx context.Context,
	stockSymbol string,
	asOf time.Time,
) (*models.StockPrice, error) {
	query := `
		SELECT
			id,
			stock_symbol,
			price,
			price_time,
			fetched_at,
			is_stale
		FROM stock_prices
		WHERE stock_symbol = $1
		  AND price_time <= $2
		ORDER BY price_time DESC
		LIMIT 1
	`

	var price models.StockPrice

	err := r.db.QueryRow(
		ctx,
		query,
		stockSymbol,
		asOf,
	).Scan(
		&price.ID,
		&price.StockSymbol,
		&price.Price,
		&price.PriceTime,
		&price.FetchedAt,
		&price.IsStale,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPriceNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"failed to get historical price for %s: %w",
			stockSymbol,
			err,
		)
	}

	return &price, nil
}

func (r *PriceRepository) MarkPricesStale(
	ctx context.Context,
	staleBefore time.Time,
) error {
	query := `
		UPDATE stock_prices
		SET is_stale = TRUE
		WHERE price_time < $1
		  AND is_stale = FALSE
	`

	_, err := r.db.Exec(ctx, query, staleBefore)
	if err != nil {
		return fmt.Errorf("failed to mark stale prices: %w", err)
	}

	return nil
}

func (r *PriceRepository) CreatePriceID() string {
	return uuid.New().String()
}

func (r *PriceRepository) ListActiveSymbols(
	ctx context.Context,
	at time.Time,
) ([]string, error) {
	query := `
		SELECT s.symbol
		FROM stocks s
		WHERE s.status = 'ACTIVE'
		  AND NOT EXISTS (
		      SELECT 1
		      FROM corporate_actions ca
		      WHERE ca.stock_symbol = s.symbol
		        AND ca.action_type IN ('MERGER', 'DELISTING')
		        AND ca.effective_at <= $1
		  )
		ORDER BY s.symbol
	`

	rows, err := r.db.Query(ctx, query, at)
	if err != nil {
		return nil, fmt.Errorf("failed to list active symbols: %w", err)
	}
	defer rows.Close()

	symbols := make([]string, 0)

	for rows.Next() {
		var symbol string
		if err := rows.Scan(&symbol); err != nil {
			return nil, fmt.Errorf("failed to scan active symbol: %w", err)
		}
		symbols = append(symbols, symbol)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate active symbols: %w", err)
	}

	return symbols, nil
}
