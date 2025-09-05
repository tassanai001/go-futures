package risk

import "testing"

func TestRiskReward(t *testing.T) {
    rr := RiskReward(100, 95, 110)
    if rr != 2.0 {
        t.Fatalf("expected 2.0, got %v", rr)
    }
}

func TestQtyFromRisk(t *testing.T) {
    qty := QtyFromRisk(100, 100, 95) // per-unit risk 5 -> qty 20
    if qty != 20 {
        t.Fatalf("expected 20, got %v", qty)
    }
}

