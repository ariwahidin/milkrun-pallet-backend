# Milk Run Pallet Backend

Backend replacement for the Excel-based pallet stock tracking sheet.
Go + Fiber + GORM, SQL Server, JWT authentication.

## Stack

- **Framework:** Fiber v2 (lightweight, fasthttp-based)
- **ORM:** GORM with `SkipDefaultTransaction` + `PrepareStmt` enabled for performance
- **DB:** SQL Server (`gorm.io/driver/sqlserver`)
- **Auth:** JWT access token (short-lived) + rotating refresh token (hash-only storage)

## A note on `go.mod`

This project was built in a sandboxed environment without access to
`proxy.golang.org` / `golang.org` / `gorm.io`, so `go.mod` contains a
block of `replace` directives pointing those import paths at their
GitHub source mirrors (`github.com/golang/*`, `github.com/go-gorm/*`,
etc.) so the build could resolve dependencies directly via `git`.

**On your own machine with normal internet access, you can remove all
the `replace` lines at the bottom of `go.mod`** and run `go mod tidy` —
it'll resolve everything from the canonical proxy instead. Functionally
it makes no difference; the mirrors are official read-only mirrors of
the same code. Leaving the replace lines in also works fine — it's your
call.

## Setup

1. Copy `.env.example` to `.env` and fill in your SQL Server credentials
   and a long random `JWT_ACCESS_SECRET` (32+ chars).

2. Install dependencies:
   ```bash
   go mod tidy
   ```

3. Create the first admin user (the `/auth/register` endpoint requires
   an existing admin token, so bootstrap directly):
   ```bash
   go run ./cmd/seed
   ```
   Change the username/password inside `cmd/seed/main.go` before running
   in any real environment, and change the password immediately after
   first login.

4. Run the server (auto-migrates the schema on startup):
   ```bash
   go run .
   ```

   Or build a binary:
   ```bash
   go build -o milkrun-backend .
   ./milkrun-backend
   ```

## API overview

All protected routes require `Authorization: Bearer <access_token>`.

| Method | Path | Role | Notes |
|---|---|---|---|
| POST | `/api/v1/auth/login` | public | rate-limited |
| POST | `/api/v1/auth/refresh` | public | rotates refresh token |
| POST | `/api/v1/auth/logout` | public | revokes refresh token |
| POST | `/api/v1/auth/register` | admin | create additional users |
| GET/POST/PUT/DELETE | `/api/v1/suppliers` | admin (write) | |
| GET/POST/PUT/DELETE | `/api/v1/pallet-types` | admin (write) | |
| GET/POST/PUT/DELETE | `/api/v1/routes` | admin (write) | route = ordered list of suppliers |
| GET/POST | `/api/v1/trips` | admin, transporter | recording a trip recalculates DailyStock |
| GET | `/api/v1/daily-stocks` | any authenticated | filter by `supplier_id`, `pallet_type_id`, `from`, `to`, `status` |
| PUT | `/api/v1/daily-stocks/forecast` | admin | sets Forecast D-1, recomputes Balance/Status |

## Business logic (Excel → code mapping)

| Excel column | Field | Formula |
|---|---|---|
| Stock Awal | `DailyStock.OpeningStock` | previous day's `ClosingStock` |
| Empty Masuk | `TripStop.PalletDroppedQty` | sum per day |
| Empty Keluar | `TripStop.PalletPickedUpQty` | sum per day |
| Stock Akhir | `DailyStock.ClosingStock` | `OpeningStock + EmptyMasuk - EmptyKeluar` |
| Forecast D-1 | `DailyStock.ForecastQty` | manual admin input |
| Saldo | `DailyStock.Balance` | `ClosingStock - ForecastQty` |
| Safety Stock | `DailyStock.SafetyStock` | from `Supplier.SafetyStock` master data |
| Status | `DailyStock.Status` | `NG` if `ClosingStock < ForecastQty`, else `OK` |

## Known scope limitations (by design, per current requirements)

- No automatic route optimization (VRP) — routes/stops are manually ordered.
- No capacity or time-window validation on trips.
- No cascading recalculation: if a backdated trip is entered, only that
  date's `DailyStock` is recalculated — later dates need a manual
  recalculation call if you start allowing backdated entries.
- Login rate limiting uses in-memory storage — fine for a single
  instance; swap for a shared store (e.g. Redis) if you scale out.

  2026/08/06 14:12:21 admin user created — username: admin, password: ChangeMe123! (log in and change it immediately)
