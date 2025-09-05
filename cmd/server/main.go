package main

import (
    "context"
    "encoding/json"
    "bufio"
    "log"
    "net/http"
    "os"
    "strconv"
    "strings"
    "time"

    ih "go-futures/internal/http"
    "go-futures/internal/binance"
    "go-futures/internal/notify"
    "go-futures/internal/service"
)

type config struct {
    Port                 string
    AllowedSymbols       map[string]struct{}
    DefaultLeverage      int
    RiskPctPerTrade      float64
    MinRR                float64
    MinSLDistancePct     float64
    CacheTTLExchangeInfo time.Duration
    SimBalanceUSDT       float64
    DryRun               bool
}

func getenv(key, def string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return def
}

func mustParseFloat(s string, def float64) float64 {
    if s == "" {
        return def
    }
    if v, err := strconv.ParseFloat(s, 64); err == nil {
        return v
    }
    return def
}

func mustParseInt(s string, def int) int {
    if s == "" {
        return def
    }
    if v, err := strconv.Atoi(s); err == nil {
        return v
    }
    return def
}

func parseAllowedSymbols(csv string) map[string]struct{} {
    m := make(map[string]struct{})
    for _, tok := range strings.Split(csv, ",") {
        sym := strings.TrimSpace(strings.ToUpper(tok))
        if sym != "" {
            m[sym] = struct{}{}
        }
    }
    return m
}

func loadConfig() config {
    allowed := parseAllowedSymbols(getenv("ALLOWED_SYMBOLS", "BTCUSDT,ETHUSDT"))
    minSLPct := mustParseFloat(getenv("MIN_SL_DISTANCE_PCT", "0.0005"), 0.0005) // 0.05%
    minRR := mustParseFloat(getenv("MIN_RR", "1.2"), 1.2)
    riskPct := mustParseFloat(getenv("RISK_PCT_PER_TRADE", "0.75"), 0.75)
    lev := mustParseInt(getenv("DEFAULT_LEVERAGE", "5"), 5)
    simBal := mustParseFloat(getenv("SIM_BALANCE_USDT", "10000"), 10000)
    ttl, _ := time.ParseDuration(getenv("CACHE_TTL_EXCHANGEINFO", "60s"))
    dry := getenv("BINANCE_API_KEY", "") == "" || getenv("BINANCE_API_SECRET", "") == ""

    return config{
        Port:                 getenv("PORT", "8080"),
        AllowedSymbols:       allowed,
        DefaultLeverage:      lev,
        RiskPctPerTrade:      riskPct,
        MinRR:                minRR,
        MinSLDistancePct:     minSLPct,
        CacheTTLExchangeInfo: ttl,
        SimBalanceUSDT:       simBal,
        DryRun:               dry,
    }
}

func cors(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Access-Control-Allow-Origin", "*")
        w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
        w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
        if r.Method == http.MethodOptions {
            w.WriteHeader(http.StatusNoContent)
            return
        }
        next.ServeHTTP(w, r)
    })
}

func healthz(w http.ResponseWriter, _ *http.Request) {
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
}

func main() {
    // Load local env file if present (non-fatal)
    _ = loadEnvFile("configs/.env")
    cfg := loadConfig()

    // Wire dependencies
    var bclient binance.Client
    if cfg.DryRun {
        bclient = binance.NewNoopClient(
            os.Getenv("BINANCE_BASE_URL"),
            os.Getenv("BINANCE_API_KEY"),
            os.Getenv("BINANCE_API_SECRET"),
            cfg.CacheTTLExchangeInfo,
            cfg.SimBalanceUSDT,
        )
    } else {
        bclient = binance.NewRESTClient(
            os.Getenv("BINANCE_BASE_URL"),
            os.Getenv("BINANCE_API_KEY"),
            os.Getenv("BINANCE_API_SECRET"),
            cfg.CacheTTLExchangeInfo,
        )
    }

    notifier := notify.NewLineMessaging(
        os.Getenv("LINE_CHANNEL_ACCESS_TOKEN"),
        os.Getenv("LINE_TO"), // userId, groupId, or roomId
    )

    svc := service.New(service.Config{
        AllowedSymbols:   cfg.AllowedSymbols,
        DefaultLeverage:  cfg.DefaultLeverage,
        RiskPctPerTrade:  cfg.RiskPctPerTrade,
        MinRR:            cfg.MinRR,
        MinSLDistancePct: cfg.MinSLDistancePct,
    }, bclient, notifier)

    mux := http.NewServeMux()
    mux.HandleFunc("/healthz", healthz)
    mux.Handle("/order", ih.OrderHandler(svc))
    // Serve minimal UI if present
    mux.Handle("/", http.FileServer(http.Dir("web")))

    srv := &http.Server{ // graceful defaults
        Addr:              ":" + cfg.Port,
        Handler:           cors(mux),
        ReadHeaderTimeout: 5 * time.Second,
    }

    log.Printf("server listening on :%s (dry_run=%v)", cfg.Port, cfg.DryRun)
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        log.Fatalf("server error: %v", err)
    }
    _ = context.Background() // silence unused import in some setups
}

// loadEnvFile loads simple KEY=VALUE lines from a file (ignores # comments).
// Existing environment variables take precedence and are not overridden.
func loadEnvFile(path string) error {
    f, err := os.Open(path)
    if err != nil {
        return err
    }
    defer f.Close()
    s := bufio.NewScanner(f)
    for s.Scan() {
        line := strings.TrimSpace(s.Text())
        if line == "" || strings.HasPrefix(line, "#") { continue }
        if i := strings.IndexByte(line, '='); i > 0 {
            k := strings.TrimSpace(line[:i])
            v := strings.TrimSpace(line[i+1:])
            if _, exists := os.LookupEnv(k); !exists {
                _ = os.Setenv(k, strings.Trim(v, `"'`))
            }
        }
    }
    return s.Err()
}
