# Lean Binance Futures Order System — Final Plan (MVP)

> **Stack:** Go (HTTP API), Binance USDT‑M Futures (Testnet first), LINE Notify, Minimal HTML/CSS/JS (vanilla)

---

## 0) Objectives
- Receive trade idea via **`POST /order`** (entry, SL, TP) and convert to a **safe, bracketed live order**.
- Compute **R:R** and **position size** from **account balance** and **mark price**.
- Place **MARKET entry** + attach **reduce‑only SL/TP**.
- Notify via **LINE** on success/failure (concise summary).
- Keep everything **lean**: no DB, no dashboards, no idempotency in MVP.

---

## 1) Scope (MVP)
- **Single endpoint:** `POST /order` (JSON)
- **Order type:** MARKET only
- **Margin mode:** ISOLATED (fixed)
- **Leverage:** fixed globally via ENV (e.g. 5x)
- **Risk per trade:** fixed globally via ENV (e.g. 0.75%)
- **Symbols:** USDT‑M only (config allowlist)
- **Deployment:** Testnet first

**Out of scope (deferred):** LIMIT/STOP entries, OCO, daily loss limit, exposure caps, DB/audit, idempotency, web UI auth, metrics.

---

## 2) API Contract
### 2.1 Request (Client → API)
```json
{
  "symbol": "BTCUSDT",
  "side": "LONG",
  "entry_price": 95250.0,
  "stop_loss": 92750.0,
  "take_profit": 100000.0
}
```
- `side`: `LONG` | `SHORT`

### 2.2 Response (API → Client)
```json
{
  "accepted": true,
  "reason": null,
  "computed": {
    "risk_reward_ratio": 1.9,
    "risk_pct_per_trade": 0.75,
    "position_size_qty": 0.123,
    "notional_usdt": 11720.0
  },
  "binance": {
    "entry_order_id": "123456789",
    "sl_order_id": "987654321",
    "tp_order_id": "555555555"
  }
}
```
- On reject: `accepted=false` and `reason` string.

---

## 3) Validation (Server‑side)
- [ ] `symbol` in allowlist & exists in USDT‑M exchangeInfo
- [ ] `side` ∈ {LONG, SHORT}
- [ ] Price relations:
  - LONG: `SL < Entry < TP`
  - SHORT: `TP < Entry < SL`
- [ ] `R:R ≥ MIN_RR` (MVP: 1.2) — configurable
- [ ] SL distance ≥ **0.05%** of entry (guard too‑tight stops)
- [ ] Lot/tick rounding: quantity respects `stepSize`; prices respect `tickSize`
- [ ] `minNotional` satisfied after rounding
- [ ] Use fixed `leverage` (ENV) and `ISOLATED` mode

Client‑side (UI) mirrors basic checks for UX but **server is source of truth**.

---

## 4) Risk & Sizing Logic
Let **E**=entry, **SL**, **TP**, **B**=balanceUSDT, **r**=riskPctPerTrade/100.

- **R:R** = `abs(TP − E) / abs(E − SL)`
- **riskCash** = `B * r`
- **qty_raw** = `riskCash / abs(E − SL)`  (USDT‑M perp approximation)
- **qty** = `roundToStep(qty_raw)` from `lotSize.stepSize`
- **notional** = `E * qty`  → must be ≥ `minNotional`

**Notes:**
- Use **Mark Price** for risk calculations and sanity checks.
- Entry is **MARKET**; SL/TP are **STOP‑MARKET** / **TAKE_PROFIT‑MARKET**, both **reduceOnly**.
- Fees/funding ignored in MVP (accepted slippage); tighten in next phase.

---

## 5) Order Placement Flow
1. **Validate** request.
2. **Fetch** `exchangeInfo` (cached) for `symbol` → tick/lot/minNotional.
3. **Fetch** account **USDT balance** and **Mark Price**.
4. **Compute** R:R, qty, notional; reject if invalid.
5. **Set leverage** (once per symbol on startup or lazy‑set) & `ISOLATED`.
6. **Send Entry**: `MARKET` buy/sell with `qty`.
7. **Place SL**: `STOP_MARKET` at `stop_loss`, `reduceOnly=true`.
8. **Place TP**: `TAKE_PROFIT_MARKET` at `take_profit`, `reduceOnly=true`.
9. **Respond** to client with ids & computed info.
10. **Notify LINE** success/failure (succinct message).

Error handling (MVP): fail fast, return single `reason` string; best‑effort rollback is **out of scope**.

---

## 6) Integrations
### 6.1 Binance (USDT‑M Testnet)
- REST endpoints used (minimal set):
  - `GET /fapi/v1/exchangeInfo`
  - `GET /fapi/v1/premiumIndex` (mark price)
  - `GET /fapi/v2/balance` (or account snapshot equiv.)
  - `POST /fapi/v1/leverage` (once)
  - `POST /fapi/v1/marginType` (ISOLATED once)
  - `POST /fapi/v1/order` (MARKET entry)
  - `POST /fapi/v1/order` (STOP_MARKET SL, TAKE_PROFIT_MARKET TP, reduceOnly)

### 6.2 LINE Notify
- Send single compact text per order outcome.
- Example success:
    ```
      ✅ ORDER SENT
      BTCUSDT LONG 0.123x5 (Isolated)
      Entry≈95,250 | SL 92,750 | TP 100,000
      R:R 1.90 | Risk 0.75% | Notional ≈ 11,720
      entryId: 123456789
    ```
- Example reject:
    ```
      ❌ ORDER REJECTED
      BTCUSDT LONG
      Reason: R:R below 1.2 (0.95)
    ```

---

## 7) Configuration (ENV)
```
BINANCE_API_KEY=
BINANCE_API_SECRET=
BINANCE_BASE_URL=https://testnet.binancefuture.com
DEFAULT_LEVERAGE=5
RISK_PCT_PER_TRADE=0.75
MIN_RR=1.2
ALLOWED_SYMBOLS=BTCUSDT,ETHUSDT,BNBUSDT
LINE_NOTIFY_TOKEN=
CACHE_TTL_EXCHANGEINFO=60s
```

---

## 8) Minimal UI (HTML/JS) Plan
- **Single static page** with fields: `symbol<select>`, `side<select>`, `entry_price`, `stop_loss`, `take_profit`.
- Live preview of **R:R** and basic relation checks.
- On **Submit** → native `confirm()` showing a summary; if OK → `POST /order` with JSON.
- Show `alert/toast` on success or error; no frameworks.
- Optional config: `API_BASE_URL` for cross‑origin API; enable CORS on API.

**Client‑side checks:**
- `symbol` not empty; `side` in {LONG, SHORT}; `entry/sl/tp` > 0
- Relation rule (LONG/SHORT) must hold
- Display R:R and warn if `< MIN_RR`, but still allow confirm

> A working snippet is ready from the previous step; reuse as the official MVP UI.

---

## 9) Project Structure (Go)
```
/cmd/server/main.go            // wire HTTP, load env
/internal/http/handler.go      // POST /order -> service
/internal/service/trade.go     // validate, compute, send
/internal/binance/client.go    // REST calls (minimal)
/internal/risk/calc.go         // R:R, qty, rounding helpers
/internal/notify/line.go       // LINE notify
/internal/types/types.go       // request/response structs
/internal/util/round.go        // tick/lot rounding
```
- Logging: stdout (structured JSON optional).
- No DB in MVP; consider in v2.

---

## 10) Testing Plan (MVP)
**Happy paths**
- LONG valid → accepted + IDs returned
- SHORT valid → accepted + IDs returned

**Reject cases**
- Wrong price relation (LONG or SHORT)
- R:R < MIN_RR
- SL distance too tight (< 0.05%)
- Notional < minNotional after rounding
- Symbol not allowed

**Resilience**
- Network error to Binance → return `accepted=false` with `reason`
- Malformed JSON → 400

UI smoke tests: field validation, confirm dialog, POST success/fail display.

---

## 11) Roadmap (Post‑MVP)
- Idempotency & clientOrderId map; replay‑safe retries
- Daily loss limit, exposure caps, per‑symbol risk caps
- LIMIT entries, IOC/FOK, OCO bracketing
- Fee/slippage/funding in risk model; dynamic risk
- WebSocket tracking (fills/position/mark price)
- Persistence (DB) & audit trail; metrics & alerting
- Role‑based API auth & UI login

---

## 12) Security Notes (Minimum)
- Keep API keys in secure ENV/secret store; never expose to UI
- Use HTTPS; enable CORS only for the intended UI origin
- Separate testnet vs mainnet configs
- Basic rate‑limiting at reverse proxy (optional)

---

## 13) Deliverables (MVP)
- Go server implementing `POST /order` with above logic
- Minimal static HTML page (from prior snippet)
- `.env.example` with required variables
- README with quick‑start steps (Testnet)

---

## 14) Quick‑Start Steps
1. Create `.env` from sample; fill testnet keys & LINE token.
2. Run server: `go run ./cmd/server` (bind `:8080`).
3. Serve UI (same origin or set `API_BASE_URL`).
4. Submit forms for BTCUSDT LONG/SHORT; verify LINE notifications.
