package services

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
)

func TestRewardRequestHashIsDeterministic(t *testing.T) {
	request := models.CreateRewardRequest{
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "TCS",
		Quantity:       "2.500000",
		RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
		IdempotencyKey: "test-key",
	}

	first := rewardRequestHash(request)
	second := rewardRequestHash(request)

	if first == "" {
		t.Fatal("expected request hash, got empty string")
	}

	if first != second {
		t.Fatalf("expected deterministic hash, got %s and %s", first, second)
	}
}

func TestCreateRewardSuccessCreatesBalancedLedger(t *testing.T) {
	repo := newFakeRewardRepository()
	repo.users["00000000-0000-0000-0000-000000000001"] = true
	repo.stocks["TCS"] = true

	ledger := &fakeLedgerRepository{}
	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: ledger,
		priceService: &fakePriceProvider{
			prices: map[string]decimal.Decimal{
				"TCS": decimal.RequireFromString("1057.0000"),
			},
		},
	}

	reward, err := service.CreateReward(context.Background(), models.CreateRewardRequest{
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "tcs",
		Quantity:       "2.500000",
		RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
		IdempotencyKey: "reward-1",
	})
	if err != nil {
		t.Fatalf("expected reward creation to succeed, got error: %v", err)
	}

	if reward.StockSymbol != "TCS" {
		t.Fatalf("expected stock symbol to be normalized, got %s", reward.StockSymbol)
	}

	if len(ledger.transactions) != 1 {
		t.Fatalf("expected 1 ledger transaction, got %d", len(ledger.transactions))
	}

	if len(ledger.entries) != 9 {
		t.Fatalf("expected 9 ledger entries, got %d", len(ledger.entries))
	}

	assertLedgerBalances(t, ledger.entries)
}

func TestCreateRewardValidationAndExistenceErrors(t *testing.T) {
	repo := newFakeRewardRepository()
	ledger := &fakeLedgerRepository{}
	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: ledger,
		priceService: &fakePriceProvider{
			prices: map[string]decimal.Decimal{"TCS": decimal.RequireFromString("1057.0000")},
		},
	}

	testCases := []struct {
		name    string
		request models.CreateRewardRequest
		wantErr error
	}{
		{
			name: "invalid user id",
			request: models.CreateRewardRequest{
				UserID:         "bad-uuid",
				StockSymbol:    "TCS",
				Quantity:       "1.000000",
				RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
				IdempotencyKey: "reward-invalid-user",
			},
			wantErr: ErrInvalidUserID,
		},
		{
			name: "invalid quantity precision",
			request: models.CreateRewardRequest{
				UserID:         "00000000-0000-0000-0000-000000000001",
				StockSymbol:    "TCS",
				Quantity:       "1.1234567",
				RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
				IdempotencyKey: "reward-invalid-quantity",
			},
			wantErr: ErrInvalidQuantityPrecision,
		},
		{
			name: "unknown user",
			request: models.CreateRewardRequest{
				UserID:         "00000000-0000-0000-0000-000000000001",
				StockSymbol:    "TCS",
				Quantity:       "1.000000",
				RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
				IdempotencyKey: "reward-unknown-user",
			},
			wantErr: ErrUserDoesNotExist,
		},
		{
			name: "unknown stock",
			request: models.CreateRewardRequest{
				UserID:         "00000000-0000-0000-0000-000000000001",
				StockSymbol:    "UNKNOWN",
				Quantity:       "1.000000",
				RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
				IdempotencyKey: "reward-unknown-stock",
			},
			wantErr: ErrStockDoesNotExist,
		},
	}

	repo.users["00000000-0000-0000-0000-000000000001"] = false

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "unknown stock" {
				repo.users["00000000-0000-0000-0000-000000000001"] = true
			}
			if tc.name == "unknown stock" {
				repo.stocks = map[string]bool{}
			} else {
				repo.stocks["TCS"] = true
			}

			_, err := service.CreateReward(context.Background(), tc.request)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestCreateRewardIdempotencyAndConflict(t *testing.T) {
	repo := newFakeRewardRepository()
	repo.users["00000000-0000-0000-0000-000000000001"] = true
	repo.stocks["TCS"] = true

	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: &fakeLedgerRepository{},
		priceService: &fakePriceProvider{
			prices: map[string]decimal.Decimal{"TCS": decimal.RequireFromString("1057.0000")},
		},
	}

	request := models.CreateRewardRequest{
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "TCS",
		Quantity:       "2.500000",
		RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
		IdempotencyKey: "same-key",
	}

	first, err := service.CreateReward(context.Background(), request)
	if err != nil {
		t.Fatalf("first reward failed: %v", err)
	}

	second, err := service.CreateReward(context.Background(), request)
	if err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf("expected same reward ID on replay, got %s and %s", first.ID, second.ID)
	}

	_, err = service.CreateReward(context.Background(), models.CreateRewardRequest{
		UserID:         request.UserID,
		StockSymbol:    request.StockSymbol,
		Quantity:       "3.000000",
		RewardedAt:     request.RewardedAt,
		IdempotencyKey: request.IdempotencyKey,
	})
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
}

func TestCreateRewardConcurrentDuplicateRequestsReturnSingleReward(t *testing.T) {
	repo := newFakeRewardRepository()
	repo.users["00000000-0000-0000-0000-000000000001"] = true
	repo.stocks["TCS"] = true

	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: &fakeLedgerRepository{},
		priceService: &fakePriceProvider{
			prices: map[string]decimal.Decimal{"TCS": decimal.RequireFromString("1057.0000")},
		},
	}

	request := models.CreateRewardRequest{
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "TCS",
		Quantity:       "1.000000",
		RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
		IdempotencyKey: "concurrent-key",
	}

	const workers = 8
	results := make(chan string, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reward, err := service.CreateReward(context.Background(), request)
			if err != nil {
				errs <- err
				return
			}

			results <- reward.ID
		}()
	}

	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		t.Fatalf("unexpected error from concurrent request: %v", err)
	}

	seen := make(map[string]bool)
	for id := range results {
		seen[id] = true
	}

	if len(seen) != 1 {
		t.Fatalf("expected exactly one reward ID, got %d", len(seen))
	}
}

func TestCreateRewardAdjustmentSupportsMergerAndIdempotency(t *testing.T) {
	repo := newFakeRewardRepository()
	repo.users["00000000-0000-0000-0000-000000000001"] = true

	reward := models.Reward{
		ID:             "11111111-1111-1111-1111-111111111111",
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "ABC",
		Quantity:       "10.000000",
		RewardedAt:     time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
		IdempotencyKey: "reward-abc",
		RequestHash:    "hash",
	}
	repo.rewards[reward.ID] = reward
	repo.byKey[reward.IdempotencyKey] = reward.ID
	target := "XYZ"
	repo.actions = []models.CorporateAction{
		{
			ActionType:       "MERGER",
			StockSymbol:      "ABC",
			TargetSymbol:     &target,
			RatioNumerator:   "1.000000",
			RatioDenominator: "2.000000",
			EffectiveAt:      time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC),
		},
	}

	ledger := &fakeLedgerRepository{}
	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: ledger,
		priceService:     &fakePriceProvider{},
	}

	adjustment, err := service.CreateRewardAdjustment(context.Background(), models.CreateRewardAdjustmentRequest{
		RewardID:       reward.ID,
		Quantity:       "4.000000",
		AdjustedAt:     time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC),
		IdempotencyKey: "adjustment-1",
		Reason:         "compliance reversal",
	})
	if err != nil {
		t.Fatalf("expected adjustment to succeed, got %v", err)
	}

	if adjustment.EffectiveStockSymbol != "XYZ" {
		t.Fatalf("expected merger to convert stock symbol to XYZ, got %s", adjustment.EffectiveStockSymbol)
	}

	if adjustment.EffectiveQuantity != "2.000000" {
		t.Fatalf("expected effective quantity 2.000000, got %s", adjustment.EffectiveQuantity)
	}

	assertLedgerBalances(t, ledger.entries)

	replayed, err := service.CreateRewardAdjustment(context.Background(), models.CreateRewardAdjustmentRequest{
		RewardID:       reward.ID,
		Quantity:       "4.000000",
		AdjustedAt:     time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC),
		IdempotencyKey: "adjustment-1",
		Reason:         "compliance reversal",
	})
	if err != nil {
		t.Fatalf("expected idempotent adjustment replay to succeed, got %v", err)
	}

	if replayed.ID != adjustment.ID {
		t.Fatalf("expected same adjustment ID on replay, got %s and %s", replayed.ID, adjustment.ID)
	}
}

func TestCreateRewardAdjustmentRejectsOverAdjustment(t *testing.T) {
	repo := newFakeRewardRepository()
	reward := models.Reward{
		ID:             "11111111-1111-1111-1111-111111111111",
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "TCS",
		Quantity:       "1.500000",
		RewardedAt:     time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
		IdempotencyKey: "reward-tcs",
		RequestHash:    "hash",
	}
	repo.rewards[reward.ID] = reward
	repo.byKey[reward.IdempotencyKey] = reward.ID

	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: &fakeLedgerRepository{},
		priceService:     &fakePriceProvider{},
	}

	_, err := service.CreateRewardAdjustment(context.Background(), models.CreateRewardAdjustmentRequest{
		RewardID:       reward.ID,
		Quantity:       "2.000000",
		AdjustedAt:     time.Date(2026, 8, 21, 10, 0, 0, 0, time.UTC),
		IdempotencyKey: "adjustment-too-large",
		Reason:         "refund",
	})
	if !errors.Is(err, ErrAdjustmentExceedsReward) {
		t.Fatalf("expected ErrAdjustmentExceedsReward, got %v", err)
	}
}

func TestRewardAdjustmentConcurrency(t *testing.T) {
	repo := newFakeRewardRepository()
	reward := models.Reward{
		ID:             "11111111-1111-1111-1111-111111111111",
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "TCS",
		Quantity:       "1.500000",
		RewardedAt:     time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
		IdempotencyKey: "reward-tcs",
		RequestHash:    "hash",
	}
	repo.rewards[reward.ID] = reward
	repo.byKey[reward.IdempotencyKey] = reward.ID
	repo.users[reward.UserID] = true

	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: &fakeLedgerRepository{},
		priceService:     &fakePriceProvider{},
	}

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := service.CreateRewardAdjustment(context.Background(), models.CreateRewardAdjustmentRequest{
				RewardID:       reward.ID,
				Quantity:       "0.500000",
				AdjustedAt:     time.Date(2026, 8, 21, 10, 0, 0, 0, time.UTC),
				IdempotencyKey: "adjustment-concurrent-" + string(rune(i)),
				Reason:         "refund",
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}

	wg.Wait()
	close(errs)

	exceedsErrs := 0
	for err := range errs {
		if errors.Is(err, ErrAdjustmentExceedsReward) {
			exceedsErrs++
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	if exceedsErrs != workers-3 {
		t.Fatalf("expected %d errors, got %d", workers-3, exceedsErrs)
	}
}

func TestRewardLedgerRoundingExactBalance(t *testing.T) {
	repo := newFakeRewardRepository()
	repo.users["00000000-0000-0000-0000-000000000001"] = true
	repo.stocks["TCS"] = true

	ledger := &fakeLedgerRepository{}
	service := &RewardService{
		db:               &fakeDB{},
		rewardRepository: repo,
		ledgerRepository: ledger,
		priceService: &fakePriceProvider{
			prices: map[string]decimal.Decimal{
				"TCS": decimal.RequireFromString("100.1234"),
			},
		},
	}

	_, err := service.CreateReward(context.Background(), models.CreateRewardRequest{
		UserID:         "00000000-0000-0000-0000-000000000001",
		StockSymbol:    "TCS",
		Quantity:       "1.111111",
		RewardedAt:     time.Date(2026, 8, 27, 13, 0, 0, 0, time.UTC),
		IdempotencyKey: "reward-round",
	})
	if err != nil {
		t.Fatalf("expected reward creation to succeed, got error: %v", err)
	}

	assertLedgerBalances(t, ledger.entries)
}

func assertLedgerBalances(t *testing.T, entries []models.LedgerEntry) {
	t.Helper()

	stockDebits := map[string]decimal.Decimal{}
	stockCredits := map[string]decimal.Decimal{}
	inrDebit := decimal.Zero
	inrCredit := decimal.Zero

	for _, entry := range entries {
		if entry.Quantity != nil {
			quantity := decimal.RequireFromString(*entry.Quantity)
			if entry.EntryType == "DEBIT" {
				stockDebits[*entry.StockSymbol] = stockDebits[*entry.StockSymbol].Add(quantity)
			} else {
				stockCredits[*entry.StockSymbol] = stockCredits[*entry.StockSymbol].Add(quantity)
			}
		}

		if entry.INRAmount != nil {
			amount := decimal.RequireFromString(*entry.INRAmount)
			if entry.EntryType == "DEBIT" {
				inrDebit = inrDebit.Add(amount)
			} else {
				inrCredit = inrCredit.Add(amount)
			}
		}
	}

	if !inrDebit.Equal(inrCredit) {
		t.Fatalf("expected INR debits and credits to balance, got debit=%s credit=%s", inrDebit, inrCredit)
	}

	for symbol, debit := range stockDebits {
		credit := stockCredits[symbol]
		if !debit.Equal(credit) {
			t.Fatalf("expected stock debits and credits to balance for %s, got debit=%s credit=%s", symbol, debit, credit)
		}
	}
}
