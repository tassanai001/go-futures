package util

import "math"

func RoundToStepFloor(value, step float64) float64 {
    if step <= 0 {
        return value
    }
    return math.Floor(value/step) * step
}

func RoundToTick(value, tick float64) float64 {
    if tick <= 0 {
        return value
    }
    return math.Round(value/tick) * tick
}

func AlmostEqual(a, b, eps float64) bool {
    return math.Abs(a-b) <= eps
}

