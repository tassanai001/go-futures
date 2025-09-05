package notify

import (
    "log"
    "net/http"
    "net/url"
    "strings"
    "time"
)

type Notifier interface {
    Success(text string)
    Failure(text string)
}

type lineNotifier struct {
    token string
    httpc *http.Client
}

func NewLineNotifier(token string) Notifier {
    return &lineNotifier{token: token, httpc: &http.Client{Timeout: 5 * time.Second}}
}

func (l *lineNotifier) post(text string) {
    if l.token == "" {
        log.Printf("LINE: %s", text)
        return
    }
    form := url.Values{"message": []string{text}}
    req, _ := http.NewRequest(http.MethodPost, "https://notify-api.line.me/api/notify", strings.NewReader(form.Encode()))
    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
    req.Header.Set("Authorization", "Bearer "+l.token)
    resp, err := l.httpc.Do(req)
    if err != nil {
        log.Printf("LINE error: %v", err)
        return
    }
    _ = resp.Body.Close()
}

func (l *lineNotifier) Success(text string) { l.post(text) }
func (l *lineNotifier) Failure(text string) { l.post(text) }
