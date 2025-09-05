package risk

import "math"

func RiskReward(entry, sl, tp float64) float64 {
    numer := math.Abs(tp - entry)
    denom := math.Abs(entry - sl)
    if denom == 0 {
        return 0
    }
    return numer / denom
}

func QtyFromRisk(riskCash, entry, sl float64) float64 {
    perUnitRisk := math.Abs(entry - sl)
    if perUnitRisk <= 0 {
        return 0
    }
    return riskCash / perUnitRisk
}

func Notional(entry, qty float64) float64 {
    return entry * qty
}

