# PayWallet (Go)

Card-to-wallet backend: JWT + TOTP 2FA, Paystack deposits, MoMo withdrawals.

## Stack

- Go API (chi, pgx, goose)
- PostgreSQL 16
- Paystack
- Docker Compose (recommended)

## Run with Docker (API + database)

1. Ensure `.env` exists (copy from `.env.example` and set real secrets / Paystack keys).
2. Start everything:

```bash
docker compose up --build
```

- API: http://localhost:5000  
- Docs: http://localhost:5000/api/scalar  
- Deposit demo (when `NODE_ENV=development`): http://localhost:5000/deposit-paystack-demo  
- Postgres: `localhost:5432` (credentials from `.env`)

Migrations run automatically when the API container starts.

Stop:

```bash
docker compose down
```

Reset DB volume:

```bash
docker compose down -v
```

## Notes

- Compose sets `POSTGRES_HOST=postgres`; the API builds the DB URL from `POSTGRES_*` (your `.env` `DATABASE_URL` is ignored inside containers).
- `JWT_REFRESH_SECRET` is unused (refresh tokens are opaque DB rows).
- Ledger fixes vs the old Node app: successful MoMo transfers mark the withdrawal transaction `SUCCESS`; deposit webhooks validate amount/currency; stuck `INITIATED` transfers are surfaced by the pending job; admin resolve errors when `transferCode` is missing.
