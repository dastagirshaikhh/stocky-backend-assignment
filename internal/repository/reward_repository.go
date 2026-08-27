package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stocky-backend-assignment/internal/models"
)

var (
	ErrRewardNotFound           = errors.New("reward not found")
	ErrRewardAdjustmentNotFound = errors.New("reward adjustment not found")
)

type RewardRepository struct {
	db *pgxpool.Pool
}

func NewRewardRepository(db *pgxpool.Pool) *RewardRepository {
	return &RewardRepository{
		db: db,
	}
}

func (r *RewardRepository) Create(
	ctx context.Context,
	tx pgx.Tx,
	reward models.Reward,
) error {
	query := `
		INSERT INTO reward_events (
			id,
			user_id,
			stock_symbol,
			quantity,
			rewarded_at,
			idempotency_key,
			request_hash
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := tx.Exec(
		ctx,
		query,
		reward.ID,
		reward.UserID,
		reward.StockSymbol,
		reward.Quantity,
		reward.RewardedAt,
		reward.IdempotencyKey,
		reward.RequestHash,
	)

	if err != nil {
		return fmt.Errorf("failed to create reward: %w", err)
	}

	return nil
}

func (r *RewardRepository) FindByIdempotencyKey(
	ctx context.Context,
	key string,
) (*models.Reward, error) {
	query := `
		SELECT
			id,
			user_id,
			stock_symbol,
			quantity,
			rewarded_at,
			idempotency_key,
			request_hash,
			created_at
		FROM reward_events
		WHERE idempotency_key = $1
	`

	var reward models.Reward

	err := r.db.QueryRow(ctx, query, key).Scan(
		&reward.ID,
		&reward.UserID,
		&reward.StockSymbol,
		&reward.Quantity,
		&reward.RewardedAt,
		&reward.IdempotencyKey,
		&reward.RequestHash,
		&reward.CreatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRewardNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find reward: %w", err)
	}

	return &reward, nil
}

func (r *RewardRepository) FindByID(
	ctx context.Context,
	tx pgx.Tx,
	rewardID string,
) (*models.Reward, error) {
	query := `
		SELECT
			id,
			user_id,
			stock_symbol,
			quantity,
			rewarded_at,
			idempotency_key,
			request_hash,
			created_at
		FROM reward_events
		WHERE id = $1 FOR UPDATE
	`

	var reward models.Reward

	err := tx.QueryRow(ctx, query, rewardID).Scan(
		&reward.ID,
		&reward.UserID,
		&reward.StockSymbol,
		&reward.Quantity,
		&reward.RewardedAt,
		&reward.IdempotencyKey,
		&reward.RequestHash,
		&reward.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRewardNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find reward by ID: %w", err)
	}

	return &reward, nil
}

func (r *RewardRepository) UserExists(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
) (bool, error) {
	var exists bool

	err := tx.QueryRow(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`,
		userID,
	).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("failed to check user: %w", err)
	}

	return exists, nil
}

func (r *RewardRepository) StockIsRewardable(
	ctx context.Context,
	tx pgx.Tx,
	stockSymbol string,
	at time.Time,
) (bool, error) {
	var exists bool

	err := tx.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1
			FROM stocks s
			WHERE s.symbol = $1
			  AND s.status = 'ACTIVE'
			  AND NOT EXISTS (
			      SELECT 1
			      FROM corporate_actions ca
			      WHERE ca.stock_symbol = s.symbol
			        AND ca.action_type IN ('MERGER', 'DELISTING')
			        AND ca.effective_at <= $2
			  )
		)`,
		stockSymbol,
		at,
	).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("failed to check stock: %w", err)
	}

	return exists, nil
}

func (r *RewardRepository) CreateAdjustment(
	ctx context.Context,
	tx pgx.Tx,
	adjustment models.RewardAdjustment,
) error {
	query := `
		INSERT INTO reward_adjustments (
			id,
			reward_id,
			user_id,
			original_stock_symbol,
			effective_stock_symbol,
			original_quantity,
			effective_quantity,
			adjusted_at,
			idempotency_key,
			request_hash,
			reason
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`

	_, err := tx.Exec(
		ctx,
		query,
		adjustment.ID,
		adjustment.RewardID,
		adjustment.UserID,
		adjustment.OriginalStockSymbol,
		adjustment.EffectiveStockSymbol,
		adjustment.OriginalQuantity,
		adjustment.EffectiveQuantity,
		adjustment.AdjustedAt,
		adjustment.IdempotencyKey,
		adjustment.RequestHash,
		adjustment.Reason,
	)
	if err != nil {
		return fmt.Errorf("failed to create reward adjustment: %w", err)
	}

	return nil
}

func (r *RewardRepository) FindAdjustmentByIdempotencyKey(
	ctx context.Context,
	key string,
) (*models.RewardAdjustment, error) {
	query := `
		SELECT
			id,
			reward_id,
			user_id,
			original_stock_symbol,
			effective_stock_symbol,
			original_quantity,
			effective_quantity,
			adjusted_at,
			idempotency_key,
			request_hash,
			reason,
			created_at
		FROM reward_adjustments
		WHERE idempotency_key = $1
	`

	var adjustment models.RewardAdjustment

	err := r.db.QueryRow(ctx, query, key).Scan(
		&adjustment.ID,
		&adjustment.RewardID,
		&adjustment.UserID,
		&adjustment.OriginalStockSymbol,
		&adjustment.EffectiveStockSymbol,
		&adjustment.OriginalQuantity,
		&adjustment.EffectiveQuantity,
		&adjustment.AdjustedAt,
		&adjustment.IdempotencyKey,
		&adjustment.RequestHash,
		&adjustment.Reason,
		&adjustment.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRewardAdjustmentNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("failed to find reward adjustment: %w", err)
	}

	return &adjustment, nil
}

func (r *RewardRepository) GetAdjustedOriginalQuantity(
	ctx context.Context,
	tx pgx.Tx,
	rewardID string,
) (string, error) {
	var quantity string

	err := tx.QueryRow(
		ctx,
		`
			SELECT COALESCE(SUM(original_quantity), 0)::text
			FROM reward_adjustments
			WHERE reward_id = $1
		`,
		rewardID,
	).Scan(&quantity)
	if err != nil {
		return "", fmt.Errorf("failed to query adjusted quantity: %w", err)
	}

	return quantity, nil
}

func (r *RewardRepository) ListCorporateActionsInRange(
	ctx context.Context,
	tx pgx.Tx,
	start time.Time,
	end time.Time,
) ([]models.CorporateAction, error) {
	query := `
		SELECT
			id,
			action_type,
			stock_symbol,
			target_symbol,
			ratio_numerator,
			ratio_denominator,
			effective_at,
			metadata,
			created_at
		FROM corporate_actions
		WHERE effective_at > $1
		  AND effective_at <= $2
		ORDER BY effective_at, created_at, id
	`

	rows, err := tx.Query(ctx, query, start, end)
	if err != nil {
		return nil, fmt.Errorf("failed to list corporate actions: %w", err)
	}
	defer rows.Close()

	actions := make([]models.CorporateAction, 0)

	for rows.Next() {
		var action models.CorporateAction
		var targetSymbol *string
		var metadataBytes []byte

		if err := rows.Scan(
			&action.ID,
			&action.ActionType,
			&action.StockSymbol,
			&targetSymbol,
			&action.RatioNumerator,
			&action.RatioDenominator,
			&action.EffectiveAt,
			&metadataBytes,
			&action.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan corporate action: %w", err)
		}

		action.TargetSymbol = targetSymbol
		if len(metadataBytes) > 0 {
			if err := json.Unmarshal(metadataBytes, &action.Metadata); err != nil {
				return nil, fmt.Errorf("failed to unmarshal corporate action metadata: %w", err)
			}
		}

		actions = append(actions, action)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate corporate actions: %w", err)
	}

	return actions, nil
}
