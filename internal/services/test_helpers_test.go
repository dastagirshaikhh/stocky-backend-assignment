package services

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"stocky-backend-assignment/internal/models"
	"stocky-backend-assignment/internal/repository"
)

type fakeDB struct {
	mu sync.Mutex
}

func (f *fakeDB) Begin(context.Context) (pgx.Tx, error) {
	f.mu.Lock()
	return &fakeTx{db: f}, nil
}

type fakeRow struct {
	err error
}

func (r fakeRow) Scan(...any) error {
	return r.err
}

type fakeTx struct {
	db     *fakeDB
	closed bool
}

func (f *fakeTx) Begin(context.Context) (pgx.Tx, error) { return f, nil }
func (f *fakeTx) Commit(context.Context) error {
	if !f.closed {
		f.closed = true
		f.db.mu.Unlock()
	}
	return nil
}
func (f *fakeTx) Rollback(context.Context) error {
	if !f.closed {
		f.closed = true
		f.db.mu.Unlock()
	}
	return nil
}
func (f *fakeTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, nil
}
func (f *fakeTx) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults { return nil }
func (f *fakeTx) LargeObjects() pgx.LargeObjects                         { return pgx.LargeObjects{} }
func (f *fakeTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, nil
}
func (f *fakeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (f *fakeTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (f *fakeTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return fakeRow{err: pgx.ErrNoRows}
}
func (f *fakeTx) Conn() *pgx.Conn { return nil }

type fakeRewardRepository struct {
	mu          sync.Mutex
	rewards     map[string]models.Reward
	byKey       map[string]string
	adjustments map[string]models.RewardAdjustment
	adjByKey    map[string]string
	users       map[string]bool
	stocks      map[string]bool
	actions     []models.CorporateAction
}

func newFakeRewardRepository() *fakeRewardRepository {
	return &fakeRewardRepository{
		rewards:     make(map[string]models.Reward),
		byKey:       make(map[string]string),
		adjustments: make(map[string]models.RewardAdjustment),
		adjByKey:    make(map[string]string),
		users:       make(map[string]bool),
		stocks:      make(map[string]bool),
	}
}

func (f *fakeRewardRepository) Create(_ context.Context, _ pgx.Tx, reward models.Reward) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if existingID, exists := f.byKey[reward.IdempotencyKey]; exists {
		if existingReward, ok := f.rewards[existingID]; ok && existingReward.RequestHash != reward.RequestHash {
			return &pgconn.PgError{Code: "23505"}
		}

		return &pgconn.PgError{Code: "23505"}
	}

	f.rewards[reward.ID] = reward
	f.byKey[reward.IdempotencyKey] = reward.ID
	return nil
}

func (f *fakeRewardRepository) FindByIdempotencyKey(_ context.Context, key string) (*models.Reward, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	rewardID, exists := f.byKey[key]
	if !exists {
		return nil, repository.ErrRewardNotFound
	}

	reward := f.rewards[rewardID]
	return &reward, nil
}

func (f *fakeRewardRepository) FindByID(_ context.Context, _ pgx.Tx, rewardID string) (*models.Reward, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	reward, exists := f.rewards[rewardID]
	if !exists {
		return nil, repository.ErrRewardNotFound
	}

	return &reward, nil
}

func (f *fakeRewardRepository) UserExists(_ context.Context, _ pgx.Tx, userID string) (bool, error) {
	return f.users[userID], nil
}

func (f *fakeRewardRepository) StockIsRewardable(_ context.Context, _ pgx.Tx, stockSymbol string, at time.Time) (bool, error) {
	if !f.stocks[stockSymbol] {
		return false, nil
	}

	for _, action := range f.actions {
		if action.StockSymbol == stockSymbol &&
			(action.ActionType == "MERGER" || action.ActionType == "DELISTING") &&
			!action.EffectiveAt.After(at) {
			return false, nil
		}
	}

	return true, nil
}

func (f *fakeRewardRepository) CreateAdjustment(_ context.Context, _ pgx.Tx, adjustment models.RewardAdjustment) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if existingID, exists := f.adjByKey[adjustment.IdempotencyKey]; exists {
		if existing, ok := f.adjustments[existingID]; ok && existing.RequestHash != adjustment.RequestHash {
			return &pgconn.PgError{Code: "23505"}
		}

		return &pgconn.PgError{Code: "23505"}
	}

	f.adjustments[adjustment.ID] = adjustment
	f.adjByKey[adjustment.IdempotencyKey] = adjustment.ID
	return nil
}

func (f *fakeRewardRepository) FindAdjustmentByIdempotencyKey(_ context.Context, key string) (*models.RewardAdjustment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	adjustmentID, exists := f.adjByKey[key]
	if !exists {
		return nil, repository.ErrRewardAdjustmentNotFound
	}

	adjustment := f.adjustments[adjustmentID]
	return &adjustment, nil
}

func (f *fakeRewardRepository) GetAdjustedOriginalQuantity(_ context.Context, _ pgx.Tx, rewardID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	total := decimal.Zero
	for _, adjustment := range f.adjustments {
		if adjustment.RewardID != rewardID {
			continue
		}

		quantity := decimal.RequireFromString(adjustment.OriginalQuantity)
		total = total.Add(quantity)
	}

	return total.String(), nil
}

func (f *fakeRewardRepository) ListCorporateActionsInRange(_ context.Context, _ pgx.Tx, start time.Time, end time.Time) ([]models.CorporateAction, error) {
	actions := make([]models.CorporateAction, 0)
	for _, action := range f.actions {
		if action.EffectiveAt.After(start) && !action.EffectiveAt.After(end) {
			actions = append(actions, action)
		}
	}

	sort.Slice(actions, func(i, j int) bool {
		return actions[i].EffectiveAt.Before(actions[j].EffectiveAt)
	})

	return actions, nil
}

type fakeLedgerRepository struct {
	mu           sync.Mutex
	transactions []models.LedgerTransaction
	entries      []models.LedgerEntry
}

func (f *fakeLedgerRepository) CreateTransaction(_ context.Context, _ pgx.Tx, transaction models.LedgerTransaction) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transactions = append(f.transactions, transaction)
	return nil
}

func (f *fakeLedgerRepository) CreateEntry(_ context.Context, _ pgx.Tx, entry models.LedgerEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, entry)
	return nil
}

type fakePriceProvider struct {
	prices map[string]decimal.Decimal
	errs   map[string]error
}

func (f *fakePriceProvider) GetPrice(_ context.Context, stockSymbol string) (decimal.Decimal, error) {
	if err, exists := f.errs[stockSymbol]; exists {
		return decimal.Zero, err
	}

	price, exists := f.prices[stockSymbol]
	if !exists {
		return decimal.Zero, errors.New("price unavailable")
	}

	return price, nil
}

type fakePortfolioRepository struct {
	userExists    bool
	todayRewards  []models.TodayStockReward
	holdingEvents []models.HoldingEvent
	firstActivity time.Time
	hasActivity   bool
	actions       []models.CorporateAction
}

func (f *fakePortfolioRepository) GetTodayRewards(context.Context, string, time.Time, time.Time) ([]models.TodayStockReward, error) {
	return f.todayRewards, nil
}

func (f *fakePortfolioRepository) GetHoldings(context.Context, string) ([]models.HoldingEvent, error) {
	return f.holdingEvents, nil
}

func (f *fakePortfolioRepository) UserExists(context.Context, string) (bool, error) {
	return f.userExists, nil
}

func (f *fakePortfolioRepository) GetHistoricalINR(context.Context, string) (time.Time, bool, error) {
	return f.firstActivity, f.hasActivity, nil
}

func (f *fakePortfolioRepository) ListCorporateActions(context.Context) ([]models.CorporateAction, error) {
	return f.actions, nil
}

type fakePriceReader struct {
	bySymbol map[string]*models.StockPrice
	byDate   map[string]*models.StockPrice
	errs     map[string]error
}

func (f *fakePriceReader) GetLatestUsablePrice(_ context.Context, stockSymbol string, asOf time.Time, _ time.Duration) (*models.StockPrice, error) {
	if price, exists := f.byDate[stockSymbol+"|"+asOf.Format("2006-01-02")]; exists {
		return price, nil
	}

	if err, exists := f.errs[stockSymbol+"|"+asOf.Format("2006-01-02")]; exists {
		return nil, err
	}

	if err, exists := f.errs[stockSymbol]; exists {
		return nil, err
	}

	if price, exists := f.bySymbol[stockSymbol]; exists {
		return price, nil
	}

	return nil, repository.ErrPriceNotFound
}

func (f *fakePriceReader) GetLatestHistoricalPrice(_ context.Context, stockSymbol string, asOf time.Time) (*models.StockPrice, error) {
	if price, exists := f.byDate[stockSymbol+"|"+asOf.Format("2006-01-02")]; exists {
		return price, nil
	}

	if err, exists := f.errs[stockSymbol+"|"+asOf.Format("2006-01-02")]; exists {
		return nil, err
	}

	if err, exists := f.errs[stockSymbol]; exists {
		return nil, err
	}

	if price, exists := f.bySymbol[stockSymbol]; exists {
		return price, nil
	}

	return nil, repository.ErrPriceNotFound
}

type fakePriceUpdaterRepository struct {
	activeSymbols []string
	markedBefore  []time.Time
	savedPrices   []models.StockPrice
	listErr       error
	saveErrs      map[string]error
}

func (f *fakePriceUpdaterRepository) ListActiveSymbols(context.Context, time.Time) ([]string, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.activeSymbols, nil
}

func (f *fakePriceUpdaterRepository) MarkPricesStale(_ context.Context, staleBefore time.Time) error {
	f.markedBefore = append(f.markedBefore, staleBefore)
	return nil
}

func (f *fakePriceUpdaterRepository) SavePrice(_ context.Context, price models.StockPrice) error {
	if err, exists := f.saveErrs[price.StockSymbol]; exists {
		return err
	}

	f.savedPrices = append(f.savedPrices, price)
	return nil
}

type fakePriceGenerator struct {
	prices map[string]models.StockPrice
	errs   map[string]error
}

func (f *fakePriceGenerator) GeneratePrice(_ context.Context, stockSymbol string) (models.StockPrice, error) {
	if err, exists := f.errs[stockSymbol]; exists {
		return models.StockPrice{}, err
	}

	return f.prices[stockSymbol], nil
}
