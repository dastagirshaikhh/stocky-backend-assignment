# Stocky Backend Assignment

A small Go backend for handling stock rewards for Stocky's users.

The service:

- Records stock rewards
- Calculates brokerage, STT, and GST
- Maintains a double-entry ledger
- Handles duplicate reward requests using idempotency
- Stores stock-price snapshots
- Calculates current and historical portfolio values
- Supports reward adjustments

## Tech Stack

- Go
- Gin
- PostgreSQL
- pgx
- shopspring/decimal

## Project Structure

```text
stocky-backend-assignment/
│
├── cmd/
│   └── server/
│       └── main.go
│
├── internal/
│   ├── config/              # Environment configuration
│   ├── database/            # PostgreSQL connection
│   ├── handlers/            # HTTP handlers
│   ├── models/              # Request/response models
│   ├── repository/          # Database queries
│   └── services/            # Business logic
│
├── migrations/
│   ├── 001_initial_schema.sql
│   ├── 002_seed_data.sql
│   └── 003_assignment_extensions.sql
│
├── postman/
│   └── Stocky.postman_collection.json
│
├── .env.example
├── .gitignore
├── go.mod
├── go.sum
└── README.md
```

## How It Works

```text
Client
  |
  v
HTTP API
  |
  v
Handler
  |
  v
Service Layer
  |
  +-------------------+
  |                   |
  v                   v
Repository        Price Service
  |                   |
  v                   v
PostgreSQL        Stock Prices
```

For a reward:

```text
POST /reward
      |
      v
Validate request
      |
      v
Check idempotency
      |
      v
Check user + stock
      |
      v
Get stock price
      |
      v
Calculate fees
      |
      v
PostgreSQL transaction
      |
      +--> reward_events
      +--> ledger_transactions
      +--> ledger_entries
      |
      v
Commit
```

## Database

Main tables:

- `users`
- `stocks`
- `stock_prices`
- `reward_events`
- `ledger_accounts`
- `ledger_transactions`
- `ledger_entries`
- `reward_adjustments`
- `corporate_actions`

### Relationships

```mermaid
erDiagram
    USERS ||--o{ REWARD_EVENTS : receives
    STOCKS ||--o{ REWARD_EVENTS : rewarded
    STOCKS ||--o{ STOCK_PRICES : has
    LEDGER_TRANSACTIONS ||--o{ LEDGER_ENTRIES : contains
    LEDGER_ACCOUNTS ||--o{ LEDGER_ENTRIES : uses
    REWARD_EVENTS ||--o{ REWARD_ADJUSTMENTS : adjusted
```

Stock quantities use `NUMERIC(18,6)` and INR amounts use `NUMERIC(18,4)`.

The application uses `shopspring/decimal` for calculations.

## Setup

Create a PostgreSQL database named:

```text
assignment
```

Create a `.env` file:

```env
DATABASE_URL=postgres://postgres:YOUR_PASSWORD@localhost:5432/assignment
PORT=8080
```

Run the migrations in order:

```powershell
psql -U postgres -d assignment -f migrations\001_initial_schema.sql
psql -U postgres -d assignment -f migrations\002_seed_data.sql
psql -U postgres -d assignment -f migrations\003_assignment_extensions.sql
```

Install dependencies:

```powershell
go mod tidy
```

## Run

```powershell
go run ./cmd/server
```

Or build and run:

```powershell
go build -o stocky-server.exe ./cmd/server
.\stocky-server.exe
```

The API runs on:

```text
http://localhost:8080
```

## API Endpoints

### Health

```http
GET /health
```

Response:

```json
{
  "status": "ok",
  "database": "connected"
}
```

### Create Reward

```http
POST /reward
```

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

Successful response:

```text
201 Created
```

### Today's Stocks

```http
GET /today-stocks/{userId}
```

Example response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "stocks": [
    {
      "stock_symbol": "TCS",
      "quantity": "2.500000"
    }
  ]
}
```

### Historical INR

```http
GET /historical-inr/{userId}
```

Example response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "history": [
    {
      "date": "2026-08-26",
      "inr_value": "1500.0000"
    }
  ]
}
```

### Stats

```http
GET /stats/{userId}
```

Example response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "today_shares": [
    {
      "stock_symbol": "TCS",
      "quantity": "2.500000"
    }
  ],
  "current_portfolio_inr": "2642.5000"
}
```

### Portfolio

Bonus endpoint:

```http
GET /portfolio/{userId}
```

Example response:

```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "holdings": [
    {
      "stock_symbol": "TCS",
      "quantity": "2.500000",
      "price": "1057.0000",
      "inr_value": "2642.5000"
    }
  ],
  "total_inr": "2642.5000"
}
```

### Reward Adjustment

```http
POST /reward-adjustment
```

Creates a separate adjustment/reversal transaction without changing the original reward record.

## Idempotency

Each reward request has an `idempotency_key`.

A SHA-256 request hash is generated from:

```text
user_id|stock_symbol|quantity|rewarded_at
```

Behavior:

```text
Same idempotency key + same request
    -> existing reward is returned

Same idempotency key + different request
    -> 409 Conflict
```

The database also has a unique constraint on the idempotency key.

## Fees

For a purchase value:

```text
purchase value = quantity × stock price
```

Fees are calculated as:

```text
Brokerage = purchase value × 0.1%

STT = purchase value × 0.1%

GST = Brokerage × 18%
```

The fees are tracked internally in the ledger.

## Double-Entry Ledger

A successful reward creates one ledger transaction with entries for:

```text
USER_STOCK_HOLDINGS
STOCKY_STOCK_INVENTORY

STOCK_PURCHASE_EXPENSE
BROKERAGE_EXPENSE
STT_EXPENSE
GST_EXPENSE
STOCKY_CASH
```

Stock movement:

```text
DEBIT  USER_STOCK_HOLDINGS
CREDIT STOCKY_STOCK_INVENTORY
```

INR movement:

```text
DEBIT  STOCK_PURCHASE_EXPENSE
DEBIT  BROKERAGE_EXPENSE
DEBIT  STT_EXPENSE
DEBIT  GST_EXPENSE
CREDIT STOCKY_CASH
```

Reward creation and ledger writes happen in the same PostgreSQL transaction.

## Hourly Stock Prices

A background Go ticker refreshes mock stock prices every hour.

The prices are stored in `stock_prices` with:

- price
- price time
- fetch time
- stale status

The latest persisted price is used for portfolio valuation.

## Precision

Stock quantities:

```text
NUMERIC(18,6)
```

INR amounts:

```text
NUMERIC(18,4)
```

Application calculations use `shopspring/decimal` to avoid floating-point rounding issues.

## Edge Cases

### Duplicate rewards

Handled using the idempotency key, request hash, and database unique constraint.

### Stock splits

Corporate actions are kept separate from the original reward records so historical rewards do not need to be rewritten.

### Mergers

Corporate-action records can map an old security to a successor security while preserving historical records.

### Delisting

New rewards are only accepted for active stocks. Existing historical rewards remain available.

### Price downtime

The system keeps persisted price snapshots and tracks freshness using `is_stale`.

### Rounding

Decimal arithmetic is used for stock and INR calculations.

### Adjustments / refunds

Adjustments are stored separately and represented through ledger transactions so the original reward history remains intact.

## Scaling

The API layer is stateless and can be scaled horizontally behind a load balancer.

For higher traffic:

- PostgreSQL read replicas can handle read-heavy queries
- Recent price data can be cached
- Price refreshes can run in background workers
- Non-critical processing can be moved to asynchronous jobs

PostgreSQL remains the source of truth for rewards and ledger data.

## Testing

Format:

```powershell
go fmt ./...
```

Update dependencies:

```powershell
go mod tidy
```

Run tests:

```powershell
go test ./...
```

Run the race detector:

```powershell
go test -race ./...
```

Run static analysis:

```powershell
go vet ./...
```

Build:

```powershell
go build -o stocky-server.exe ./cmd/server
```

## Postman

The Postman collection is available at:

```text
postman/Stocky.postman_collection.json
```

It contains the API endpoints along with idempotency and validation test cases.
