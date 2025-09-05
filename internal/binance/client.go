package binance

import (
    "fmt"
    "sync"
    "time"
)

type ExchangeInfo struct {
    TickSize    float64
    StepSize    float64
    MinNotional float64
}

type Client interface {
    GetExchangeInfo(symbol string) (ExchangeInfo, error)
    GetMarkPrice(symbol string) (float64, error)
    GetUSDTBalance() (float64, error)
    EnsureLeverage(symbol string, leverage int) error
    EnsureIsolated(symbol string) error
    PlaceMarketOrder(symbol string, side string, qty float64) (string, error)
    PlaceStopMarket(symbol string, side string, qty float64, stopPrice float64) (string, error)
    PlaceTakeProfitMarket(symbol string, side string, qty float64, tpPrice float64) (string, error)
}

// Noop client for dry-run/testing without network.
type noopClient struct {
    baseURL     string
    key         string
    secret      string
    ttl         time.Duration
    simBalance  float64

    mu          sync.Mutex
    infoCache   map[string]ExchangeInfo
    infoExpires map[string]time.Time
}

func NewNoopClient(baseURL, key, secret string, ttl time.Duration, simBalance float64) Client {
    return &noopClient{
        baseURL:     baseURL,
        key:         key,
        secret:      secret,
        ttl:         ttl,
        simBalance:  simBalance,
        infoCache:   map[string]ExchangeInfo{},
        infoExpires: map[string]time.Time{},
    }
}

func (c *noopClient) GetExchangeInfo(symbol string) (ExchangeInfo, error) {
    c.mu.Lock()
    defer c.mu.Unlock()
    now := time.Now()
    if exp, ok := c.infoExpires[symbol]; ok && now.Before(exp) {
        return c.infoCache[symbol], nil
    }
    info := ExchangeInfo{TickSize: 0.1, StepSize: 0.001, MinNotional: 5}
    c.infoCache[symbol] = info
    c.infoExpires[symbol] = now.Add(c.ttl)
    return info, nil
}

func (c *noopClient) GetMarkPrice(symbol string) (float64, error) {
    switch symbol {
    case "BTCUSDT":
        return 95000, nil
    case "ETHUSDT":
        return 3500, nil
    default:
        return 100, nil
    }
}

func (c *noopClient) GetUSDTBalance() (float64, error) {
    return c.simBalance, nil
}

func (c *noopClient) EnsureLeverage(symbol string, leverage int) error { return nil }
func (c *noopClient) EnsureIsolated(symbol string) error { return nil }

func (c *noopClient) PlaceMarketOrder(symbol string, side string, qty float64) (string, error) {
    return fmt.Sprintf("dry-%s-%s-%.4f", symbol, side, qty), nil
}

func (c *noopClient) PlaceStopMarket(symbol string, side string, qty float64, stopPrice float64) (string, error) {
    return fmt.Sprintf("dry-sl-%s-%.1f", symbol, stopPrice), nil
}

func (c *noopClient) PlaceTakeProfitMarket(symbol string, side string, qty float64, tpPrice float64) (string, error) {
    return fmt.Sprintf("dry-tp-%s-%.1f", symbol, tpPrice), nil
}
