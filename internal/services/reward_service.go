package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
	"stocky-backend-assignment/internal/repository"
)

type rewardRepository interface {
	Create(context.Context, pgx.Tx, models.Reward) error
	FindByIdempotencyKey(context.Context, string) (*models.Reward, error)
	FindByID(context.Context, pgx.Tx, string) (*models.Reward, error)
	UserExists(context.Context, pgx.Tx, string) (bool, error)
	StockIsRewardable(context.Context, pgx.Tx, string, time.Time) (bool, error)
	CreateAdjustment(context.Context, pgx.Tx, models.RewardAdjustment) error
	FindAdjustmentByIdempotencyKey(context.Context, string) (*models.RewardAdjustment, error)
	GetAdjustedOriginalQuantity(context.Context, pgx.Tx, string) (string, error)
	ListCorporateActionsInRange(context.Context, pgx.Tx, time.Time, time.Time) ([]models.CorporateAction, error)
}

type ledgerWriter interface {
	CreateTransaction(context.Context, pgx.Tx, models.LedgerTransaction) error
	CreateEntry(context.Context, pgx.Tx, models.LedgerEntry) error
}

type priceLookup interface {
	GetPrice(context.Context, string) (decimal.Decimal, error)
}

type txBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type RewardService struct {
	db               txBeginner
	rewardRepository rewardRepository
	ledgerRepository ledgerWriter
	priceService     priceLookup
}

func NewRewardService(
	db *pgxpool.Pool,
	rewardRepository *repository.RewardRepository,
	ledgerRepository *repository.LedgerRepository,
	priceService *PriceService,
) *RewardService {
	return &RewardService{
		db:               db,
		rewardRepository: rewardRepository,
		ledgerRepository: ledgerRepository,
		priceService:     priceService,
	}
}

func calculateRequestHash(parts ...string) string {
	hash := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(hash[:])
}

func rewardRequestHash(request models.CreateRewardRequest) string {
	return calculateRequestHash(
		request.UserID,
		request.StockSymbol,
		request.Quantity,
		request.RewardedAt.UTC().Format(time.RFC3339Nano),
	)
}

func adjustmentRequestHash(request models.CreateRewardAdjustmentRequest) string {
	return calculateRequestHash(
		request.RewardID,
		request.Quantity,
		request.AdjustedAt.UTC().Format(time.RFC3339Nano),
		request.Reason,
	)
}

func (s *RewardService) CreateReward(
	ctx context.Context,
	request models.CreateRewardRequest,
) (*models.Reward, error) {
	normalizedUserID, err := normalizeUserID(request.UserID)
	if err != nil {
		return nil, err
	}

	normalizedSymbol, err := normalizeStockSymbol(request.StockSymbol)
	if err != nil {
		return nil, err
	}

	normalizedIdempotencyKey, err := normalizeIdempotencyKey(request.IdempotencyKey)
	if err != nil {
		return nil, err
	}

	quantity, err := parseQuantity(request.Quantity)
	if err != nil {
		return nil, err
	}

	if err := validateQuantity(quantity); err != nil {
		return nil, err
	}

	if err := validateTimestamp(request.RewardedAt, ErrInvalidRewardTime); err != nil {
		return nil, err
	}

	request.UserID = normalizedUserID
	request.StockSymbol = normalizedSymbol
	request.IdempotencyKey = normalizedIdempotencyKey
	request.Quantity = formatQuantity(quantity)

	requestHash := rewardRequestHash(request)

	existingReward, err := s.rewardRepository.FindByIdempotencyKey(ctx, request.IdempotencyKey)
	if err == nil {
		if existingReward.RequestHash != requestHash {
			return nil, ErrIdempotencyConflict
		}

		return existingReward, nil
	}

	if !errors.Is(err, repository.ErrRewardNotFound) {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	existingReward, err = s.rewardRepository.FindByIdempotencyKey(ctx, request.IdempotencyKey)
	if err == nil {
		if existingReward.RequestHash != requestHash {
			return nil, ErrIdempotencyConflict
		}

		return existingReward, nil
	}

	if !errors.Is(err, repository.ErrRewardNotFound) {
		return nil, err
	}

	userExists, err := s.rewardRepository.UserExists(ctx, tx, request.UserID)
	if err != nil {
		return nil, err
	}

	if !userExists {
		return nil, ErrUserDoesNotExist
	}

	stockRewardable, err := s.rewardRepository.StockIsRewardable(
		ctx,
		tx,
		request.StockSymbol,
		request.RewardedAt,
	)
	if err != nil {
		return nil, err
	}

	if !stockRewardable {
		return nil, ErrStockDoesNotExist
	}

	price, err := s.priceService.GetPrice(ctx, request.StockSymbol)
	if err != nil {
		return nil, fmt.Errorf("failed to get stock price: %w", err)
	}

	purchaseValue := quantity.Mul(price)
	fees := CalculateFees(purchaseValue)

	if err := validateINR(roundINR(purchaseValue)); err != nil {
		return nil, err
	}

	reward := models.Reward{
		ID:             uuid.New().String(),
		UserID:         request.UserID,
		StockSymbol:    request.StockSymbol,
		Quantity:       formatQuantity(quantity),
		RewardedAt:     request.RewardedAt.UTC(),
		IdempotencyKey: request.IdempotencyKey,
		RequestHash:    requestHash,
	}

	if err := s.rewardRepository.Create(ctx, tx, reward); err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			existingReward, findErr := s.rewardRepository.FindByIdempotencyKey(ctx, request.IdempotencyKey)
			if findErr == nil {
				if existingReward.RequestHash != requestHash {
					return nil, ErrIdempotencyConflict
				}

				return existingReward, nil
			}

			return nil, fmt.Errorf("reward already exists but could not be retrieved: %w", findErr)
		}

		return nil, err
	}

	if err := persistRewardLedger(
		ctx,
		tx,
		s.ledgerRepository,
		reward,
		price,
		fees,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit reward transaction: %w", err)
	}

	return &reward, nil
}

func (s *RewardService) CreateRewardAdjustment(
	ctx context.Context,
	request models.CreateRewardAdjustmentRequest,
) (*models.RewardAdjustment, error) {
	if err := validateRewardID(request.RewardID); err != nil {
		return nil, err
	}

	normalizedIdempotencyKey, err := normalizeIdempotencyKey(request.IdempotencyKey)
	if err != nil {
		return nil, err
	}

	quantity, err := parseQuantity(request.Quantity)
	if err != nil {
		return nil, err
	}

	if err := validateQuantity(quantity); err != nil {
		return nil, err
	}

	if err := validateTimestamp(request.AdjustedAt, ErrInvalidAdjustmentTime); err != nil {
		return nil, err
	}

	reason := strings.TrimSpace(request.Reason)
	if reason == "" {
		return nil, ErrInvalidAdjustmentReason
	}

	request.IdempotencyKey = normalizedIdempotencyKey
	request.Quantity = formatQuantity(quantity)
	request.Reason = reason
	requestHash := adjustmentRequestHash(request)

	existingAdjustment, err := s.rewardRepository.FindAdjustmentByIdempotencyKey(ctx, request.IdempotencyKey)
	if err == nil {
		if existingAdjustment.RequestHash != requestHash {
			return nil, ErrIdempotencyConflict
		}

		return existingAdjustment, nil
	}

	if !errors.Is(err, repository.ErrRewardAdjustmentNotFound) {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin adjustment transaction: %w", err)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	existingAdjustment, err = s.rewardRepository.FindAdjustmentByIdempotencyKey(ctx, request.IdempotencyKey)
	if err == nil {
		if existingAdjustment.RequestHash != requestHash {
			return nil, ErrIdempotencyConflict
		}

		return existingAdjustment, nil
	}

	if !errors.Is(err, repository.ErrRewardAdjustmentNotFound) {
		return nil, err
	}

	reward, err := s.rewardRepository.FindByID(ctx, tx, request.RewardID)
	if err != nil {
		if errors.Is(err, repository.ErrRewardNotFound) {
			return nil, ErrRewardDoesNotExist
		}

		return nil, err
	}

	if request.AdjustedAt.Before(reward.RewardedAt) {
		return nil, ErrInvalidAdjustmentTime
	}

	alreadyAdjustedText, err := s.rewardRepository.GetAdjustedOriginalQuantity(ctx, tx, reward.ID)
	if err != nil {
		return nil, err
	}

	alreadyAdjusted, err := decimal.NewFromString(alreadyAdjustedText)
	if err != nil {
		return nil, fmt.Errorf("invalid adjusted quantity state: %w", err)
	}

	originalRewardQuantity, err := decimal.NewFromString(reward.Quantity)
	if err != nil {
		return nil, fmt.Errorf("invalid reward quantity state: %w", err)
	}

	if alreadyAdjusted.Add(quantity).GreaterThan(originalRewardQuantity) {
		return nil, ErrAdjustmentExceedsReward
	}

	actions, err := s.rewardRepository.ListCorporateActionsInRange(
		ctx,
		tx,
		reward.RewardedAt,
		request.AdjustedAt,
	)
	if err != nil {
		return nil, err
	}

	effectiveSymbol, effectiveQuantity, err := transformQuantityThroughActions(
		reward.StockSymbol,
		quantity,
		reward.RewardedAt,
		request.AdjustedAt,
		actions,
	)
	if err != nil {
		return nil, err
	}

	effectiveQuantity = roundQuantity(effectiveQuantity)

	if err := validateQuantity(effectiveQuantity); err != nil {
		return nil, err
	}

	adjustment := models.RewardAdjustment{
		ID:                   uuid.New().String(),
		RewardID:             reward.ID,
		UserID:               reward.UserID,
		OriginalStockSymbol:  reward.StockSymbol,
		EffectiveStockSymbol: effectiveSymbol,
		OriginalQuantity:     formatQuantity(quantity),
		EffectiveQuantity:    formatQuantity(effectiveQuantity),
		AdjustedAt:           request.AdjustedAt.UTC(),
		IdempotencyKey:       request.IdempotencyKey,
		RequestHash:          requestHash,
		Reason:               request.Reason,
	}

	if err := s.rewardRepository.CreateAdjustment(ctx, tx, adjustment); err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			existingAdjustment, findErr := s.rewardRepository.FindAdjustmentByIdempotencyKey(ctx, request.IdempotencyKey)
			if findErr == nil {
				if existingAdjustment.RequestHash != requestHash {
					return nil, ErrIdempotencyConflict
				}

				return existingAdjustment, nil
			}

			return nil, fmt.Errorf("adjustment already exists but could not be retrieved: %w", findErr)
		}

		return nil, err
	}

	if err := persistAdjustmentLedger(ctx, tx, s.ledgerRepository, adjustment); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit reward adjustment: %w", err)
	}

	return &adjustment, nil
}

func persistRewardLedger(
	ctx context.Context,
	tx pgx.Tx,
	ledgerRepository ledgerWriter,
	reward models.Reward,
	price decimal.Decimal,
	fees FeeBreakdown,
) error {
	quantity := decimal.RequireFromString(reward.Quantity)
	purchaseValue := quantity.Mul(price)

	ledgerTransaction := models.LedgerTransaction{
		ID:            uuid.New().String(),
		ReferenceType: "REWARD",
		ReferenceID:   reward.ID,
	}

	if err := ledgerRepository.CreateTransaction(ctx, tx, ledgerTransaction); err != nil {
		return err
	}

	stockSymbol := reward.StockSymbol
	stockQuantity := reward.Quantity
	userID := reward.UserID
	clearingMetadata := map[string]any{
		"counterparty": "external_market",
	}

	// Stock-unit subledger: Stocky buys the stock into inventory, then transfers the
	// same quantity to the user. This keeps share movements balanced independently
	// from the INR ledger.
	stockEntries := []models.LedgerEntry{
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STOCKY_STOCK_INVENTORY",
			EntryType:     "DEBIT",
			StockSymbol:   &stockSymbol,
			Quantity:      &stockQuantity,
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STOCK_PURCHASE_CLEARING",
			EntryType:     "CREDIT",
			StockSymbol:   &stockSymbol,
			Quantity:      &stockQuantity,
			Metadata:      clearingMetadata,
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "USER_STOCK_HOLDINGS",
			EntryType:     "DEBIT",
			UserID:        &userID,
			StockSymbol:   &stockSymbol,
			Quantity:      &stockQuantity,
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STOCKY_STOCK_INVENTORY",
			EntryType:     "CREDIT",
			StockSymbol:   &stockSymbol,
			Quantity:      &stockQuantity,
		},
	}

	for _, entry := range stockEntries {
		if err := ledgerRepository.CreateEntry(ctx, tx, entry); err != nil {
			return err
		}
	}

	invDec := roundINR(purchaseValue)
	brkDec := roundINR(fees.Brokerage)
	sttDec := roundINR(fees.STT)
	gstDec := roundINR(fees.GST)
	cashDec := invDec.Add(brkDec).Add(sttDec).Add(gstDec)

	inventoryCost := formatINR(invDec)
	brokerageAmount := formatINR(brkDec)
	sttAmount := formatINR(sttDec)
	gstAmount := formatINR(gstDec)
	cashAmount := formatINR(cashDec)

	// INR ledger: the stock cost is capitalized as inventory and only fees are
	// expensed. Cash is credited for the full purchase plus fee outflow.
	inrEntries := []models.LedgerEntry{
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STOCK_INVENTORY_CAPITAL",
			EntryType:     "DEBIT",
			INRAmount:     &inventoryCost,
			Metadata: map[string]any{
				"stock_symbol":    stockSymbol,
				"price_per_share": formatINR(price),
			},
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "BROKERAGE_EXPENSE",
			EntryType:     "DEBIT",
			INRAmount:     &brokerageAmount,
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STT_EXPENSE",
			EntryType:     "DEBIT",
			INRAmount:     &sttAmount,
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "GST_EXPENSE",
			EntryType:     "DEBIT",
			INRAmount:     &gstAmount,
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STOCKY_CASH",
			EntryType:     "CREDIT",
			INRAmount:     &cashAmount,
		},
	}

	for _, entry := range inrEntries {
		if err := ledgerRepository.CreateEntry(ctx, tx, entry); err != nil {
			return err
		}
	}

	return nil
}

func persistAdjustmentLedger(
	ctx context.Context,
	tx pgx.Tx,
	ledgerRepository ledgerWriter,
	adjustment models.RewardAdjustment,
) error {
	ledgerTransaction := models.LedgerTransaction{
		ID:            uuid.New().String(),
		ReferenceType: "REWARD_ADJUSTMENT",
		ReferenceID:   adjustment.ID,
	}

	if err := ledgerRepository.CreateTransaction(ctx, tx, ledgerTransaction); err != nil {
		return err
	}

	stockSymbol := adjustment.EffectiveStockSymbol
	quantity := adjustment.EffectiveQuantity
	userID := adjustment.UserID

	entries := []models.LedgerEntry{
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "STOCKY_STOCK_INVENTORY",
			EntryType:     "DEBIT",
			StockSymbol:   &stockSymbol,
			Quantity:      &quantity,
			Metadata: map[string]any{
				"original_reward_id": adjustment.RewardID,
				"reason":             adjustment.Reason,
			},
		},
		{
			ID:            uuid.New().String(),
			TransactionID: ledgerTransaction.ID,
			Account:       "USER_STOCK_HOLDINGS",
			EntryType:     "CREDIT",
			UserID:        &userID,
			StockSymbol:   &stockSymbol,
			Quantity:      &quantity,
			Metadata: map[string]any{
				"original_reward_id": adjustment.RewardID,
				"reason":             adjustment.Reason,
			},
		},
	}

	for _, entry := range entries {
		if err := ledgerRepository.CreateEntry(ctx, tx, entry); err != nil {
			return err
		}
	}

	return nil
}
