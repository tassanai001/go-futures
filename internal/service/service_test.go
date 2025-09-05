package service_test

import (
    "context"
    "net/http/httptest"
    "strings"
    "testing"

    "go-futures/internal/binance"
    ih "go-futures/internal/http"
    "go-futures/internal/notify"
    svc "go-futures/internal/service"
    "go-futures/internal/types"
)

type fakeClient struct{ info binance.ExchangeInfo; mark float64; bal float64 }

func (f fakeClient) GetExchangeInfo(symbol string) (binance.ExchangeInfo, error) { return f.info, nil }
func (f fakeClient) GetMarkPrice(symbol string) (float64, error) { return f.mark, nil }
func (f fakeClient) GetUSDTBalance() (float64, error) { return f.bal, nil }
func (f fakeClient) EnsureLeverage(symbol string, leverage int) error { return nil }
func (f fakeClient) EnsureIsolated(symbol string) error { return nil }
func (f fakeClient) PlaceMarketOrder(symbol, side string, qty float64) (string, error) { return "1", nil }
func (f fakeClient) PlaceStopMarket(symbol, side string, qty float64, stopPrice float64) (string, error) { return "2", nil }
func (f fakeClient) PlaceTakeProfitMarket(symbol, side string, qty float64, tpPrice float64) (string, error) { return "3", nil }

type nopNotify struct{}
func (nopNotify) Success(string) {}
func (nopNotify) Failure(string) {}

func newSvc() *svc.Service {
    cfg := svc.Config{
        AllowedSymbols: map[string]struct{}{"BTCUSDT": {}},
        DefaultLeverage: 5,
        RiskPctPerTrade: 1.0,
        MinRR: 1.2,
        MinSLDistancePct: 0.0005,
    }
    client := fakeClient{info: binance.ExchangeInfo{TickSize: 0.1, StepSize: 0.001, MinNotional: 5}, mark: 95000, bal: 10000}
    return svc.New(cfg, client, nopNotify{})
}

func TestService_LongHappyPath(t *testing.T) {
    svc := newSvc()
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.SideLong, EntryPrice: 95250, StopLoss: 94750, TakeProfit: 96500,
    })
    if !resp.Accepted {
        t.Fatalf("expected accepted, got reason=%v", resp.Reason)
    }
}

func TestService_ShortHappyPath(t *testing.T) {
    svc := newSvc()
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.SideShort, EntryPrice: 95250, StopLoss: 96000, TakeProfit: 94000,
    })
    if !resp.Accepted {
        t.Fatalf("expected accepted, got reason=%v", resp.Reason)
    }
}

func TestService_BuySellAccepted(t *testing.T) {
    svc := newSvc()
    // BUY should be normalized to LONG
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.Side("BUY"), EntryPrice: 100, StopLoss: 99, TakeProfit: 102,
    })
    if !resp.Accepted { t.Fatalf("BUY should be accepted: %v", resp.Reason) }

    // SELL should be normalized to SHORT
    resp = svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.Side("SELL"), EntryPrice: 100, StopLoss: 101, TakeProfit: 98,
    })
    if !resp.Accepted { t.Fatalf("SELL should be accepted: %v", resp.Reason) }
}

func TestReject_WrongRelation(t *testing.T) {
    svc := newSvc()
    // LONG but TP below entry
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.SideLong, EntryPrice: 100, StopLoss: 90, TakeProfit: 95,
    })
    if resp.Accepted {
        t.Fatal("expected reject")
    }
}

func TestReject_MinRR(t *testing.T) {
    svc := newSvc()
    // R:R too low
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.SideLong, EntryPrice: 100, StopLoss: 99.9, TakeProfit: 100.05,
    })
    if resp.Accepted {
        t.Fatal("expected reject")
    }
}

func TestReject_TightSL(t *testing.T) {
    svc := newSvc()
    // SL distance < 0.05%
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.SideLong, EntryPrice: 100, StopLoss: 99.96, TakeProfit: 101,
    })
    if resp.Accepted {
        t.Fatal("expected reject")
    }
}

func TestReject_NotionalTooLow(t *testing.T) {
    svc := newSvc()
    // Make notional too low by tiny risk distance causing small qty
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{
        Symbol: "BTCUSDT", Side: types.SideLong, EntryPrice: 100, StopLoss: 99.99, TakeProfit: 102,
    })
    if resp.Accepted {
        t.Fatal("expected reject")
    }
}

func TestReject_SymbolNotAllowed(t *testing.T) {
    cfg := svc.Config{
        AllowedSymbols: map[string]struct{}{"ETHUSDT": {}},
        DefaultLeverage: 5, RiskPctPerTrade: 1.0, MinRR: 1.2, MinSLDistancePct: 0.0005,
    }
    client := fakeClient{info: binance.ExchangeInfo{TickSize: 0.1, StepSize: 0.001, MinNotional: 5}, mark: 2000, bal: 10000}
    svc := svc.New(cfg, client, notify.NewLineMessaging("", ""))
    resp := svc.PlaceBracketOrder(context.Background(), types.OrderRequest{Symbol: "BTCUSDT", Side: types.SideLong, EntryPrice: 100, StopLoss: 95, TakeProfit: 110})
    if resp.Accepted {
        t.Fatal("expected reject for symbol not allowed")
    }
}

func TestHandler_StatusCodes(t *testing.T) {
    svc := newSvc()
    h := ih.OrderHandler(svc)
    // invalid JSON
    rr := httptest.NewRecorder()
    req := httptest.NewRequest("POST", "/order", strings.NewReader("{"))
    h.ServeHTTP(rr, req)
    if rr.Code != 400 { t.Fatalf("want 400, got %d", rr.Code) }

    // valid accept should be 200
    rr = httptest.NewRecorder()
    body := `{"symbol":"BTCUSDT","side":"LONG","entry_price":95250,"stop_loss":94750,"take_profit":96500}`
    req = httptest.NewRequest("POST", "/order", strings.NewReader(body))
    req.Header.Set("Content-Type", "application/json")
    h.ServeHTTP(rr, req)
    if rr.Code != 200 { t.Fatalf("want 200, got %d", rr.Code) }
}
