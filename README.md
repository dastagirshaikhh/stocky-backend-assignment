# Stocky Backend Assignment

Go + Gin + PostgreSQL service for rewarding fractional stock units, maintaining auditable ledger activity, and exposing current plus historical INR valuation APIs.

## Stack

- Go
- Gin
- PostgreSQL database: `assignment`
- `pgx/pgxpool`
- `shopspring/decimal`
- `logrus`

## What Is Implemented

- `POST /reward`
- `POST /reward-adjustment`
- `GET /today-stocks/{userId}`
- `GET /historical-inr/{userId}`
- `GET /stats/{userId}`
- `GET /portfolio/{userId}`
- Idempotent reward and adjustment creation
- Decimal-safe quantity and INR handling
- Hourly mock price refresh for active stocks discovered from the database
- Stale-price enforcement in current and historical valuation flows
- Corporate-action projection for stock splits, mergers, and delisting
- Graceful HTTP and background-updater shutdown

## Project Structure

```text
cmd/server/main.go
internal/config
internal/database
internal/handlers
internal/models
internal/repository
internal/services
migrations
postman/Stocky.postman_collection.json
```

## Environment

Copy `.env.example` to `.env` and set placeholders with local values.

```env
DATABASE_URL=postgres://postgres:YOUR_POSTGRES_PASSWORD@localhost:5432/assignment
PORT=8080
PRICE_STALE_AFTER_MINUTES=120
```

`.env` is ignored by git. Keep real secrets out of the repository.

## Setup

1. Create PostgreSQL database `assignment`.
2. Run migrations in order:

```powershell
psql -U postgres -d assignment -f migrations\001_initial_schema.sql
psql -U postgres -d assignment -f migrations\002_seed_data.sql
psql -U postgres -d assignment -f migrations\003_assignment_extensions.sql
```

3. Start the API:

```powershell
go run ./cmd/server
```

## Seed Data

Users:

- `00000000-0000-0000-0000-000000000001`
- `00000000-0000-0000-0000-000000000002`

Stocks:

- `RELIANCE`
- `TCS`
- `INFOSYS`

## Database Design

Core tables:

- `users`
- `stocks`
- `stock_prices`
- `reward_events`
- `reward_adjustments`
- `corporate_actions`
- `ledger_transactions`
- `ledger_entries`
- `ledger_accounts`

Important constraints:

- stock quantities: `NUMERIC(18,6)`
- INR amounts: `NUMERIC(18,4)`
- unique idempotency keys on `reward_events` and `reward_adjustments`
- positive quantity checks
- foreign keys for rewards, adjustments, stocks, and ledger rows
- indexes for reward-by-user/date, price-by-symbol/time, and action-by-symbol/effective time

## Accounting Model

The implementation keeps stock units and INR postings mathematically separate.

Stock-unit subledger for a reward:

1. `DEBIT STOCKY_STOCK_INVENTORY`
2. `CREDIT STOCK_PURCHASE_CLEARING`
3. `DEBIT USER_STOCK_HOLDINGS`
4. `CREDIT STOCKY_STOCK_INVENTORY`

INR subledger for the same reward:

1. `DEBIT STOCK_INVENTORY_CAPITAL` for purchase value
2. `DEBIT BROKERAGE_EXPENSE`
3. `DEBIT STT_EXPENSE`
4. `DEBIT GST_EXPENSE`
5. `CREDIT STOCKY_CASH` for purchase value plus fees

Adjustment/refund ledger:

1. `DEBIT STOCKY_STOCK_INVENTORY`
2. `CREDIT USER_STOCK_HOLDINGS`

Notes:

- monetary entries balance independently from stock-unit entries
- quantities and INR are never mixed in one ledger line
- original reward events are immutable
- adjustments create new transactions that reference the original reward

## Rounding Policy

- quantities are validated to at most 6 fractional digits
- INR is persisted/output at 4 fractional digits
- calculations use `shopspring/decimal`
- rounding mode at persistence/output boundaries is banker's rounding (`RoundBank`)
- calculations are not rounded early unless a persistence/output boundary requires it

## Price Policy

- stock prices are timestamped in `stock_prices`
- the stale threshold is `PRICE_STALE_AFTER_MINUTES`, default `120`
- the hourly updater marks old snapshots stale and writes fresh snapshots for currently active stocks
- valuation APIs resolve a price as of the valuation timestamp and reject prices older than the threshold
- `/portfolio`, `/stats`, and `/historical-inr` do not silently use stale prices

Current valuation behavior:

- if every holding has a usable price, `valuation_status` is `available`
- if any holding lacks a usable price, the response stays `200` but returns `valuation_status: "unavailable"` plus an `unavailable_reason`

Historical valuation behavior:

- days are generated from the user's first holding event through the day before the request date
- each day uses end-of-day holdings in IST
- each holding is valued with the latest usable price on or before that day-end timestamp
- days without holdings return `0.0000`
- if any symbol for a day has no usable price, that day is returned with `valuation_status: "unavailable"`

## Corporate Actions

Corporate actions are modeled in `corporate_actions` with:

- `action_type`
- `stock_symbol`
- `target_symbol` for mergers
- `ratio_numerator`
- `ratio_denominator`
- `effective_at`
- `metadata`

Supported behavior:

- split: multiplies the quantity on the same symbol
- merger: converts source quantity into target-symbol quantity
- delisting: blocks new rewards after the effective timestamp; holdings remain auditable and may become unpriced if no valid market price exists

Holdings are projected by replaying reward events, adjustment events, and corporate actions in time order.

## Idempotency And Concurrency

Both creation endpoints use:

- client-supplied `idempotency_key`
- a deterministic request hash
- a fast read path for retries
- a second read inside the database transaction
- the database unique constraint as final duplicate protection

Semantics:

- same key + identical request => return the existing created record safely
- same key + different request => `409 Conflict`

## APIs

### `POST /reward`

Request:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "stock_symbol": "TCS",
  "quantity": "2.500000",
  "rewarded_at": "2026-08-27T13:00:00Z",
  "idempotency_key": "reward-001"
}
```

Success:

```json
{
  "message": "reward created successfully",
  "reward": {
    "id": "uuid",
    "user_id": "00000000-0000-0000-0000-000000000001",
    "stock_symbol": "TCS",
    "quantity": "2.500000",
    "rewarded_at": "2026-08-27T13:00:00Z",
    "idempotency_key": "reward-001",
    "created_at": "2026-08-27T13:00:01Z"
  }
}
```

Validation:

- invalid UUID => `400`
- invalid quantity/precision => `400`
- invalid timestamp/body => `400`
- unknown user => `404`
- unknown, inactive, merged-away, or delisted stock => `404`
- idempotency conflict => `409`

### `POST /reward-adjustment`

Request:

```json
{
  "reward_id": "uuid-of-original-reward",
  "quantity": "1.000000",
  "adjusted_at": "2026-08-27T15:00:00Z",
  "idempotency_key": "adjustment-001",
  "reason": "manual refund"
}
```

Behavior:

- original reward is preserved
- adjustment quantity is tracked in original reward units
- if splits/mergers occurred between reward time and adjustment time, the stored effective symbol/quantity is transformed at adjustment creation time
- cumulative adjustments cannot exceed the original reward quantity

### `GET /today-stocks/{userId}`

Returns the current-day rewarded quantities grouped by symbol.

### `GET /portfolio/{userId}`

Example available response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "holdings": [
    {
      "stock_symbol": "TCS",
      "quantity": "2.500000",
      "price": "1057.0000",
      "inr_value": "2642.5000",
      "valuation_status": "available"
    }
  ],
  "total_inr": "2642.5000",
  "valuation_status": "available"
}
```

Example unavailable response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "holdings": [
    {
      "stock_symbol": "TCS",
      "quantity": "2.500000",
      "valuation_status": "unavailable",
      "unavailable_reason": "latest price for TCS is stale"
    }
  ],
  "valuation_status": "unavailable",
  "unavailable_reason": "latest price for TCS is stale"
}
```

### `GET /historical-inr/{userId}`

Example response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "history": [
    {
      "date": "2026-08-25",
      "valuation_status": "unavailable",
      "unavailable_reason": "no historical price snapshot is available for TCS"
    },
    {
      "date": "2026-08-26",
      "inr_value": "5500.0000",
      "valuation_status": "available"
    }
  ]
}
```

### `GET /stats/{userId}`

Returns today's grouped rewards plus current portfolio valuation status.

## Validation Rules

- `user_id` and `reward_id` must be UUIDs
- `stock_symbol` is trimmed and normalized to uppercase
- stock symbols accept only letters, digits, `.`, `_`, `-`
- `quantity` must be positive, within `NUMERIC(18,6)`, and use at most 6 fractional digits
- `idempotency_key` must be non-empty and at most 255 chars
- `reason` is required for adjustments

## Failure Handling

- structured logging uses `logrus`
- handlers return sanitized JSON errors
- unexpected internal errors return `500` without leaking SQL details
- background updater failures are logged and do not crash the process

## Scaling Notes

- HTTP nodes are stateless
- DB uniqueness keeps idempotency safe across multiple instances
- price refresh can move to a dedicated worker later
- replay-based holdings projection is simple and auditable; for larger scale it can be replaced with materialized balances or snapshots without changing API semantics

## Postman

`postman/Stocky.postman_collection.json` includes the implemented endpoints and common retry/conflict/error examples.

## Verification Commands

```powershell
gofmt -w .
go test ./...
go vet ./...
go test -race ./...
go build ./...
```
