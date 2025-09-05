package notify

import (
    "bytes"
    "encoding/json"
    "log"
    "net/http"
    "time"
)

type Notifier interface {
    Success(text string)
    Failure(text string)
}

// messagingNotifier uses LINE Messaging API push endpoint.
// It requires a Channel Access Token and a target ID (user/group/room).
type messagingNotifier struct {
    accessToken string
    to          string
    httpc       *http.Client
}

// NewLineMessaging creates a notifier that pushes messages to LINE via the Messaging API.
// If accessToken or to is empty, it becomes a no-op that logs locally.
func NewLineMessaging(accessToken, to string) Notifier {
    return &messagingNotifier{
        accessToken: accessToken,
        to:          to,
        httpc:       &http.Client{Timeout: 5 * time.Second},
    }
}

func (l *messagingNotifier) post(text string) {
    if l.accessToken == "" || l.to == "" {
        log.Printf("LINE (noop): %s", text)
        return
    }
    payload := map[string]any{
        "to": l.to,
        "messages": []map[string]string{{"type": "text", "text": text}},
    }
    body, _ := json.Marshal(payload)
    req, _ := http.NewRequest(http.MethodPost, "https://api.line.me/v2/bot/message/push", bytes.NewReader(body))
    req.Header.Set("Authorization", "Bearer "+l.accessToken)
    req.Header.Set("Content-Type", "application/json")
    resp, err := l.httpc.Do(req)
    if err != nil {
        log.Printf("LINE push error: %v", err)
        return
    }
    _ = resp.Body.Close()
    if resp.StatusCode/100 != 2 {
        log.Printf("LINE push failed: status=%d", resp.StatusCode)
    }
}

func (l *messagingNotifier) Success(text string) { l.post(text) }
func (l *messagingNotifier) Failure(text string) { l.post(text) }
