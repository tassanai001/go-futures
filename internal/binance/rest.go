package binance

import (
    "crypto/hmac"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net/http"
    "net/url"
    "strconv"
    "strings"
    "time"
)

type restClient struct {
    baseURL string
    key     string
    secret  string
    httpc   *http.Client

    // simple cache
    ttl         time.Duration
    eiCache     map[string]ExchangeInfo
    eiExpiresAt map[string]time.Time
}

func NewRESTClient(baseURL, key, secret string, ttl time.Duration) Client {
    return &restClient{
        baseURL:     strings.TrimRight(baseURL, "/"),
        key:         key,
        secret:      secret,
        httpc:       &http.Client{Timeout: 10 * time.Second},
        ttl:         ttl,
        eiCache:     map[string]ExchangeInfo{},
        eiExpiresAt: map[string]time.Time{},
    }
}

func (c *restClient) sign(q url.Values) string {
    mac := hmac.New(sha256.New, []byte(c.secret))
    payload := q.Encode()
    mac.Write([]byte(payload))
    return hex.EncodeToString(mac.Sum(nil))
}

func (c *restClient) doPublic(path string, q url.Values, out any) error {
    u := c.baseURL + path
    if q != nil {
        u += "?" + q.Encode()
    }
    req, _ := http.NewRequest(http.MethodGet, u, nil)
    resp, err := c.httpc.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    if resp.StatusCode/100 != 2 {
        b, _ := io.ReadAll(resp.Body)
        return fmt.Errorf("binance public %s: %s", path, strings.TrimSpace(string(b)))
    }
    return json.NewDecoder(resp.Body).Decode(out)
}

func (c *restClient) doSigned(method, path string, q url.Values, form url.Values, out any) error {
    if q == nil {
        q = url.Values{}
    }
    q.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
    q.Set("recvWindow", "5000")
    sig := c.sign(q)
    q.Set("signature", sig)

    u := c.baseURL + path + "?" + q.Encode()
    var body io.Reader
    if form != nil {
        body = strings.NewReader(form.Encode())
    }
    req, _ := http.NewRequest(method, u, body)
    req.Header.Set("X-MBX-APIKEY", c.key)
    if form != nil {
        req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
    }
    resp, err := c.httpc.Do(req)
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    if resp.StatusCode/100 != 2 {
        var berr struct{ Code int `json:"code"`; Msg string `json:"msg"` }
        b, _ := io.ReadAll(resp.Body)
        _ = json.Unmarshal(b, &berr)
        if berr.Code != 0 {
            return fmt.Errorf("binance error %d: %s", berr.Code, berr.Msg)
        }
        return fmt.Errorf("binance %s %s failed: %s", method, path, strings.TrimSpace(string(b)))
    }
    if out != nil {
        return json.NewDecoder(resp.Body).Decode(out)
    }
    return nil
}

// ExchangeInfo parsing
func (c *restClient) GetExchangeInfo(symbol string) (ExchangeInfo, error) {
    if exp, ok := c.eiExpiresAt[symbol]; ok && time.Now().Before(exp) {
        return c.eiCache[symbol], nil
    }
    var resp struct {
        Symbols []struct {
            Symbol  string `json:"symbol"`
            Filters []struct {
                FilterType string  `json:"filterType"`
                TickSize   string  `json:"tickSize"`
                StepSize   string  `json:"stepSize"`
                MinQty     string  `json:"minQty"`
                MinNotional string `json:"notional"`
                // Futures sometimes: "minNotional" or "notional" depending on endpoint version
                MinNotionalAlt string `json:"minNotional"`
            } `json:"filters"`
        } `json:"symbols"`
    }
    err := c.doPublic("/fapi/v1/exchangeInfo", url.Values{"symbol": []string{symbol}}, &resp)
    if err != nil {
        return ExchangeInfo{}, err
    }
    if len(resp.Symbols) == 0 {
        return ExchangeInfo{}, errors.New("symbol not found")
    }
    var tick, step, minNot float64
    for _, f := range resp.Symbols[0].Filters {
        switch f.FilterType {
        case "PRICE_FILTER":
            if v, e := strconv.ParseFloat(f.TickSize, 64); e == nil {
                tick = v
            }
        case "MARKET_LOT_SIZE", "LOT_SIZE":
            if v, e := strconv.ParseFloat(f.StepSize, 64); e == nil {
                step = v
            }
        case "MIN_NOTIONAL", "NOTIONAL":
            // some variants
            raw := f.MinNotional
            if raw == "" {
                raw = f.MinNotionalAlt
            }
            if v, e := strconv.ParseFloat(raw, 64); e == nil {
                minNot = v
            }
        }
    }
    if tick == 0 || step == 0 {
        return ExchangeInfo{}, errors.New("invalid exchange filters")
    }
    if minNot == 0 {
        minNot = 5 // safe default
    }
    info := ExchangeInfo{TickSize: tick, StepSize: step, MinNotional: minNot}
    c.eiCache[symbol] = info
    c.eiExpiresAt[symbol] = time.Now().Add(c.ttl)
    return info, nil
}

func (c *restClient) GetMarkPrice(symbol string) (float64, error) {
    var resp struct {
        MarkPrice string `json:"markPrice"`
    }
    if err := c.doPublic("/fapi/v1/premiumIndex", url.Values{"symbol": []string{symbol}}, &resp); err != nil {
        return 0, err
    }
    return strconv.ParseFloat(resp.MarkPrice, 64)
}

func (c *restClient) GetUSDTBalance() (float64, error) {
    // Futures balance
    var arr []struct {
        Asset            string `json:"asset"`
        Balance          string `json:"balance"`
        AvailableBalance string `json:"availableBalance"`
    }
    if err := c.doSigned(http.MethodGet, "/fapi/v2/balance", nil, nil, &arr); err != nil {
        return 0, err
    }
    for _, it := range arr {
        if strings.ToUpper(it.Asset) == "USDT" {
            if it.AvailableBalance != "" {
                return strconv.ParseFloat(it.AvailableBalance, 64)
            }
            return strconv.ParseFloat(it.Balance, 64)
        }
    }
    return 0, errors.New("USDT balance not found")
}

func (c *restClient) EnsureLeverage(symbol string, leverage int) error {
    q := url.Values{"symbol": []string{symbol}, "leverage": []string{strconv.Itoa(leverage)}}
    return c.doSigned(http.MethodPost, "/fapi/v1/leverage", q, nil, nil)
}

func (c *restClient) EnsureIsolated(symbol string) error {
    q := url.Values{"symbol": []string{symbol}, "marginType": []string{"ISOLATED"}}
    err := c.doSigned(http.MethodPost, "/fapi/v1/marginType", q, nil, nil)
    if err != nil {
        // tolerate already-isolated errors
        if strings.Contains(err.Error(), "No need to change margin type") || strings.Contains(err.Error(), "-4046") || strings.Contains(err.Error(), "-4097") {
            return nil
        }
    }
    return err
}

func (c *restClient) PlaceMarketOrder(symbol string, side string, qty float64) (string, error) {
    q := url.Values{
        "symbol":  []string{symbol},
        "side":    []string{side},
        "type":    []string{"MARKET"},
        "quantity": []string{trimFloat(qty)},
    }
    var out struct{ OrderId int64 `json:"orderId"` }
    if err := c.doSigned(http.MethodPost, "/fapi/v1/order", q, nil, &out); err != nil {
        return "", err
    }
    return strconv.FormatInt(out.OrderId, 10), nil
}

func (c *restClient) PlaceStopMarket(symbol string, side string, qty float64, stopPrice float64) (string, error) {
    q := url.Values{
        "symbol":     []string{symbol},
        "side":       []string{side},
        "type":       []string{"STOP_MARKET"},
        "reduceOnly": []string{"true"},
        "stopPrice":  []string{trimFloat(stopPrice)},
        "workingType": []string{"MARK_PRICE"},
        "quantity":   []string{trimFloat(qty)},
    }
    var out struct{ OrderId int64 `json:"orderId"` }
    if err := c.doSigned(http.MethodPost, "/fapi/v1/order", q, nil, &out); err != nil {
        return "", err
    }
    return strconv.FormatInt(out.OrderId, 10), nil
}

func (c *restClient) PlaceTakeProfitMarket(symbol string, side string, qty float64, tpPrice float64) (string, error) {
    q := url.Values{
        "symbol":     []string{symbol},
        "side":       []string{side},
        "type":       []string{"TAKE_PROFIT_MARKET"},
        "reduceOnly": []string{"true"},
        "stopPrice":  []string{trimFloat(tpPrice)},
        "workingType": []string{"MARK_PRICE"},
        "quantity":   []string{trimFloat(qty)},
    }
    var out struct{ OrderId int64 `json:"orderId"` }
    if err := c.doSigned(http.MethodPost, "/fapi/v1/order", q, nil, &out); err != nil {
        return "", err
    }
    return strconv.FormatInt(out.OrderId, 10), nil
}

func trimFloat(f float64) string {
    s := strconv.FormatFloat(f, 'f', -1, 64)
    // binance prefers up to 16 digits
    if len(s) > 18 {
        s = s[:18]
    }
    return s
}

