package http

import (
    "encoding/json"
    "net/http"

    "go-futures/internal/service"
    "go-futures/internal/types"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(code)
    _ = json.NewEncoder(w).Encode(v)
}

func OrderHandler(svc *service.Service) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
            w.WriteHeader(http.StatusMethodNotAllowed)
            return
        }
        var req types.OrderRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            reason := "invalid JSON payload"
            writeJSON(w, http.StatusBadRequest, types.OrderResponse{Accepted: false, Reason: &reason})
            return
        }
        resp := svc.PlaceBracketOrder(r.Context(), req)
        status := http.StatusOK
        if !resp.Accepted {
            status = http.StatusBadRequest
        }
        writeJSON(w, status, resp)
    })
}

