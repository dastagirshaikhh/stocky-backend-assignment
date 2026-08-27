package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stocky-backend-assignment/internal/models"
)

type PortfolioRepository struct {
	db *pgxpool.Pool
}

func NewPortfolioRepository(db *pgxpool.Pool) *PortfolioRepository {
	return &PortfolioRepository{
		db: db,
	}
}

func (r *PortfolioRepository) GetTodayRewards(
	ctx context.Context,
	userID string,
	startOfDay time.Time,
	endOfDay time.Time,
) ([]models.TodayStockReward, error) {
	query := `
		SELECT
			stock_symbol,
			SUM(quantity)
		FROM reward_events
		WHERE user_id = $1
		  AND rewarded_at >= $2
		  AND rewarded_at < $3
		GROUP BY stock_symbol
		ORDER BY stock_symbol
	`

	rows, err := r.db.Query(
		ctx,
		query,
		userID,
		startOfDay,
		endOfDay,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to query today's rewards: %w",
			err,
		)
	}
	defer rows.Close()

	rewards := make([]models.TodayStockReward, 0)

	for rows.Next() {
		var reward models.TodayStockReward

		if err := rows.Scan(
			&reward.StockSymbol,
			&reward.Quantity,
		); err != nil {
			return nil, fmt.Errorf(
				"failed to scan today's reward: %w",
				err,
			)
		}

		rewards = append(rewards, reward)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"failed to iterate today's rewards: %w",
			err,
		)
	}

	return rewards, nil
}

func (r *PortfolioRepository) GetHoldings(
	ctx context.Context,
	userID string,
) ([]models.HoldingEvent, error) {
	query := `
		SELECT
			'REWARD' AS reference_type,
			re.id::text AS reference_id,
			re.stock_symbol,
			re.quantity::text AS quantity_delta,
			re.rewarded_at AS occurred_at
		FROM reward_events re
		WHERE re.user_id = $1

		UNION ALL

		SELECT
			'REWARD_ADJUSTMENT' AS reference_type,
			ra.id::text AS reference_id,
			ra.effective_stock_symbol,
			(-ra.effective_quantity)::text AS quantity_delta,
			ra.adjusted_at AS occurred_at
		FROM reward_adjustments ra
		WHERE ra.user_id = $1

		ORDER BY occurred_at, reference_type, reference_id
	`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to query holding events: %w",
			err,
		)
	}
	defer rows.Close()

	events := make([]models.HoldingEvent, 0)

	for rows.Next() {
		var event models.HoldingEvent

		if err := rows.Scan(
			&event.ReferenceType,
			&event.ReferenceID,
			&event.StockSymbol,
			&event.QuantityDelta,
			&event.OccurredAt,
		); err != nil {
			return nil, fmt.Errorf(
				"failed to scan holding event: %w",
				err,
			)
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"failed to iterate holding events: %w",
			err,
		)
	}

	return events, nil
}

func (r *PortfolioRepository) UserExists(
	ctx context.Context,
	userID string,
) (bool, error) {
	var exists bool

	err := r.db.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1
			FROM users
			WHERE id = $1
		)`,
		userID,
	).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf(
			"failed to check user: %w",
			err,
		)
	}

	return exists, nil
}

func (r *PortfolioRepository) GetHistoricalINR(
	ctx context.Context,
	userID string,
) (time.Time, bool, error) {
	query := `
		SELECT
			MIN(occurred_at)
		FROM (
			SELECT rewarded_at AS occurred_at
			FROM reward_events
			WHERE user_id = $1
			UNION ALL
			SELECT adjusted_at AS occurred_at
			FROM reward_adjustments
			WHERE user_id = $1
		) activity
	`

	var firstActivity *time.Time

	err := r.db.QueryRow(ctx, query, userID).Scan(&firstActivity)
	if err != nil {
		return time.Time{}, false, fmt.Errorf(
			"failed to query first activity time: %w",
			err,
		)
	}

	if firstActivity == nil {
		return time.Time{}, false, nil
	}

	return *firstActivity, true, nil
}

func (r *PortfolioRepository) ListCorporateActions(
	ctx context.Context,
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
		ORDER BY effective_at, created_at, id
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query corporate actions: %w", err)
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
