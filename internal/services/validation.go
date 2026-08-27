package services

import (
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

const maxIdempotencyKeyLength = 255

var (
	ErrInvalidQuantity          = errors.New("quantity must be greater than zero")
	ErrInvalidQuantityPrecision = errors.New("quantity must have at most 6 decimal places")
	ErrQuantityOutOfRange       = errors.New("quantity exceeds NUMERIC(18,6) limits")
	ErrInvalidINRAmount         = errors.New("INR amount must not be negative")
	ErrINROutOfRange            = errors.New("INR amount exceeds NUMERIC(18,4) limits")
	ErrInvalidRewardTime        = errors.New("rewarded_at is required")
	ErrInvalidAdjustmentTime    = errors.New("adjusted_at is required")
	ErrUserDoesNotExist         = errors.New("user does not exist")
	ErrStockDoesNotExist        = errors.New("stock does not exist or is not active")
	ErrInvalidUserID            = errors.New("user_id must be a valid UUID")
	ErrInvalidRewardID          = errors.New("reward_id must be a valid UUID")
	ErrInvalidStockSymbol       = errors.New("stock_symbol must contain only letters, numbers, dots, underscores, or hyphens")
	ErrInvalidIdempotencyKey    = errors.New("idempotency_key is required and must be at most 255 characters")
	ErrInvalidAdjustmentReason  = errors.New("reason is required")
	ErrRewardDoesNotExist       = errors.New("reward does not exist")
	ErrAdjustmentExceedsReward  = errors.New("adjustment quantity exceeds the remaining reward quantity")
	ErrIdempotencyConflict      = errors.New("idempotency key has already been used with a different request")
)

func normalizeUserID(userID string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(userID))
	if err != nil {
		return "", ErrInvalidUserID
	}

	return parsed.String(), nil
}

func validateRewardID(rewardID string) error {
	if _, err := uuid.Parse(strings.TrimSpace(rewardID)); err != nil {
		return ErrInvalidRewardID
	}

	return nil
}

func normalizeStockSymbol(symbol string) (string, error) {
	normalized := strings.ToUpper(strings.TrimSpace(symbol))
	if normalized == "" || len(normalized) > 20 {
		return "", ErrInvalidStockSymbol
	}

	for _, r := range normalized {
		if unicode.IsUpper(r) || unicode.IsDigit(r) {
			continue
		}

		if r == '.' || r == '_' || r == '-' {
			continue
		}

		return "", ErrInvalidStockSymbol
	}

	return normalized, nil
}

func validateTimestamp(timestamp time.Time, zeroError error) error {
	if timestamp.IsZero() {
		return zeroError
	}

	return nil
}

func normalizeIdempotencyKey(key string) (string, error) {
	normalized := strings.TrimSpace(key)
	if normalized == "" || len(normalized) > maxIdempotencyKeyLength {
		return "", ErrInvalidIdempotencyKey
	}

	return normalized, nil
}
