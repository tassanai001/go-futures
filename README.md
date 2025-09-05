# Lean Binance Futures Order System (Go)

A lean HTTP service that converts a simple trading idea into a safe, bracketed Binance USDT‑M Futures order. It validates inputs, computes R:R and position size from account balance, places a MARKET entry with reduce‑only SL/TP, and sends a LINE Messaging API push on success/failure. A minimal static UI is served for quick manual use.

## Features
- `POST /order`: Validate symbol/side/price relations, enforce min R:R and SL distance, tick/step rounding, minNotional check.
- Order flow: MARKET entry → STOP_MARKET SL → TAKE_PROFIT_MARKET TP (both reduceOnly, MARK_PRICE triggers).
- Margin & leverage: Ensures ISOLATED margin and per‑symbol leverage.
- Notifications: LINE Messaging API push (fallback to logs if not configured).
- Minimal UI: Static HTML/JS at `/` with live R:R and relation checks.

## Project Layout
- `cmd/server/`: main HTTP server
- `internal/http/`: request handler(s)
- `internal/service/`: validation + order orchestration
- `internal/binance/`: REST client (testnet/mainnet) with signing
- `internal/risk/`, `internal/util/`, `internal/types/`
- `internal/notify/`: LINE Messaging (push)
- `web/`: minimal UI (served by the server)

## Quick Start
1) Prereqs: Go 1.21+.
2) Configure:
- `cp configs/.env.example configs/.env` and fill values (see below).
3) Run:
- `./start.sh` (loads `configs/.env`, serves API at `:PORT`, UI at `/`).
- Health: `curl :8080/healthz` → `{ "ok": "true" }`.

## Environment (configs/.env)
- Binance (Testnet recommended):
  - `BINANCE_BASE_URL=https://testnet.binancefuture.com`
  - `BINANCE_API_KEY`, `BINANCE_API_SECRET` (omit for dry‑run)
- Trading rules: `DEFAULT_LEVERAGE`, `RISK_PCT_PER_TRADE`, `MIN_RR`, `MIN_SL_DISTANCE_PCT`, `ALLOWED_SYMBOLS`
- Runtime: `PORT`, `CACHE_TTL_EXCHANGEINFO`, `SIM_BALANCE_USDT`
- LINE Messaging API: `LINE_CHANNEL_ACCESS_TOKEN`, `LINE_TO`

Dry‑run mode activates automatically if the Binance keys are absent (uses a simulated balance and no network calls).

## API
- POST `/order`
Request:
```
{
  "symbol": "BTCUSDT",
  "side": "BUY",
  "entry_price": 95250,
  "stop_loss": 94750,
  "take_profit": 96500
}
```
- `side`: `BUY` or `SELL` (LONG/SHORT also accepted; normalized internally)

Response (success):
```
{
  "accepted": true,
  "reason": null,
  "computed": {
    "risk_reward_ratio": 1.9,
    "risk_pct_per_trade": 0.75,
    "position_size_qty": 0.123,
    "notional_usdt": 11720
  },
  "binance": {
    "entry_order_id": "123456789",
    "sl_order_id": "987654321",
    "tp_order_id": "555555555"
  }
}
```

## UI
- Visit `http://localhost:8080` for the form.
- For a remote API, open with `?api=http://host:port` (shown at page bottom).

## Testing & Debugging
- Tests: `go test ./...` (service and risk tests included).
- VS Code: `.vscode/launch.json` has “Debug API Server” and “Debug Tests”.

## Notes
- One‑way mode assumed (no hedge `positionSide`). If you need Hedge Mode, we can add it.
- SL/TP use `workingType=MARK_PRICE` and `reduceOnly=true`.
- LINE Notify is deprecated; this repo uses LINE Messaging API push.
