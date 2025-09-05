package service

import (
    "context"
    "fmt"
    "math"
    "strings"

    "go-futures/internal/binance"
    "go-futures/internal/notify"
    "go-futures/internal/risk"
    "go-futures/internal/types"
    "go-futures/internal/util"
)

type Config struct {
    AllowedSymbols   map[string]struct{}
    DefaultLeverage  int
    RiskPctPerTrade  float64 // e.g., 0.75
    MinRR            float64 // e.g., 1.2
    MinSLDistancePct float64 // e.g., 0.0005 for 0.05%
}

type Service struct {
    cfg      Config
    client   binance.Client
    notifier notify.Notifier
}

func New(cfg Config, client binance.Client, notifier notify.Notifier) *Service {
    return &Service{cfg: cfg, client: client, notifier: notifier}
}

// No constructor helpers here; main wires the proper client (noop vs REST).

func (s *Service) PlaceBracketOrder(ctx context.Context, req types.OrderRequest) types.OrderResponse {
    // Normalize
    req.Symbol = strings.ToUpper(strings.TrimSpace(req.Symbol))

    // 1) Validate basic fields
    if reason := s.validateBasic(req); reason != nil {
        s.notifier.Failure(fmt.Sprintf("❌ ORDER REJECTED\n%s %s\nReason: %s", req.Symbol, req.Side, *reason))
        return types.OrderResponse{Accepted: false, Reason: reason}
    }

    // 2) Exchange info
    info, err := s.client.GetExchangeInfo(req.Symbol)
    if err != nil {
        r := "failed to fetch exchange info"
        s.notifier.Failure(r)
        return types.OrderResponse{Accepted: false, Reason: &r}
    }

    // 3) Balance & Mark price
    balance, err := s.client.GetUSDTBalance()
    if err != nil {
        r := "failed to fetch balance"
        s.notifier.Failure(r)
        return types.OrderResponse{Accepted: false, Reason: &r}
    }
    mark, err := s.client.GetMarkPrice(req.Symbol)
    if err != nil {
        r := "failed to fetch mark price"
        s.notifier.Failure(r)
        return types.OrderResponse{Accepted: false, Reason: &r}
    }

    // 4) Compute R:R and sizing
    rr := risk.RiskReward(req.EntryPrice, req.StopLoss, req.TakeProfit)
    if rr < s.cfg.MinRR {
        reason := fmt.Sprintf("R:R below %.2f (%.2f)", s.cfg.MinRR, rr)
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    if !s.validRelations(req) {
        reason := "price relation invalid for side"
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    if !s.validSLDistance(req) {
        reason := fmt.Sprintf("SL distance too tight (< %.3f%%)", s.cfg.MinSLDistancePct*100)
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    riskCash := balance * (s.cfg.RiskPctPerTrade / 100.0)
    qtyRaw := risk.QtyFromRisk(riskCash, req.EntryPrice, req.StopLoss)
    qty := util.RoundToStepFloor(qtyRaw, info.StepSize)
    if qty <= 0 {
        reason := "computed qty <= 0"
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }
    // Round prices to tick size
    sl := util.RoundToTick(req.StopLoss, info.TickSize)
    tp := util.RoundToTick(req.TakeProfit, info.TickSize)

    notional := risk.Notional(mark, qty) // use mark for sanity
    if notional < info.MinNotional {
        reason := fmt.Sprintf("notional < minNotional (%.2f < %.2f)", notional, info.MinNotional)
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    // 5) Leverage/Isolated (best effort)
    _ = s.client.EnsureIsolated(req.Symbol)
    _ = s.client.EnsureLeverage(req.Symbol, s.cfg.DefaultLeverage)

    // 6-8) Place orders
    sideStr := string(req.Side)
    entryID, err := s.client.PlaceMarketOrder(req.Symbol, sideStr, qty)
    if err != nil {
        reason := "failed to place entry order"
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    // SL is opposite direction reduceOnly; simulated in client
    slSide := oppositeSide(sideStr)
    slID, err := s.client.PlaceStopMarket(req.Symbol, slSide, qty, sl)
    if err != nil {
        reason := "failed to place stop-loss order"
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    tpID, err := s.client.PlaceTakeProfitMarket(req.Symbol, slSide, qty, tp)
    if err != nil {
        reason := "failed to place take-profit order"
        s.notifier.Failure(reason)
        return types.OrderResponse{Accepted: false, Reason: &reason}
    }

    comp := &types.Computed{
        RiskRewardRatio: rr,
        RiskPctPerTrade: s.cfg.RiskPctPerTrade,
        PositionSizeQty: qty,
        NotionalUSDT:    notional,
    }
    s.notifier.Success(fmt.Sprintf("✅ ORDER SENT\n%s %s qty=%.6f lev=%dx\nEntry≈%.2f | SL %.2f | TP %.2f\nR:R %.2f | Risk %.2f%% | Notional ≈ %.2f\nentryId: %s",
        req.Symbol, req.Side, qty, s.cfg.DefaultLeverage, req.EntryPrice, sl, tp, rr, s.cfg.RiskPctPerTrade, notional, entryID,
    ))

    return types.OrderResponse{
        Accepted: true,
        Reason:   nil,
        Computed: comp,
        Binance: &types.BinanceIDs{
            EntryOrderID: entryID,
            SLOrderID:    slID,
            TPOrderID:    tpID,
        },
    }
}

func (s *Service) validateBasic(req types.OrderRequest) *string {
    if _, ok := s.cfg.AllowedSymbols[req.Symbol]; !ok {
        r := "symbol not allowed"
        return &r
    }
    if req.Side != types.SideLong && req.Side != types.SideShort {
        r := "side must be LONG or SHORT"
        return &r
    }
    if !(req.EntryPrice > 0 && req.StopLoss > 0 && req.TakeProfit > 0) {
        r := "prices must be > 0"
        return &r
    }
    return nil
}

func (s *Service) validRelations(req types.OrderRequest) bool {
    if req.Side == types.SideLong {
        return req.StopLoss < req.EntryPrice && req.EntryPrice < req.TakeProfit
    }
    return req.TakeProfit < req.EntryPrice && req.EntryPrice < req.StopLoss
}

func (s *Service) validSLDistance(req types.OrderRequest) bool {
    dist := math.Abs(req.EntryPrice - req.StopLoss)
    return dist >= req.EntryPrice*s.cfg.MinSLDistancePct
}

func oppositeSide(side string) string {
    if side == string(types.SideLong) {
        return string(types.SideShort)
    }
    return string(types.SideLong)
}
