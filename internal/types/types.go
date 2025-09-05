package types

type Side string

const (
    SideLong  Side = "LONG"
    SideShort Side = "SHORT"
)

type OrderRequest struct {
    Symbol     string  `json:"symbol"`
    Side       Side    `json:"side"`
    EntryPrice float64 `json:"entry_price"`
    StopLoss   float64 `json:"stop_loss"`
    TakeProfit float64 `json:"take_profit"`
}

type Computed struct {
    RiskRewardRatio   float64 `json:"risk_reward_ratio"`
    RiskPctPerTrade   float64 `json:"risk_pct_per_trade"`
    PositionSizeQty   float64 `json:"position_size_qty"`
    NotionalUSDT      float64 `json:"notional_usdt"`
}

type BinanceIDs struct {
    EntryOrderID string `json:"entry_order_id"`
    SLOrderID    string `json:"sl_order_id"`
    TPOrderID    string `json:"tp_order_id"`
}

type OrderResponse struct {
    Accepted bool        `json:"accepted"`
    Reason   *string     `json:"reason"`
    Computed *Computed   `json:"computed,omitempty"`
    Binance  *BinanceIDs `json:"binance,omitempty"`
}

