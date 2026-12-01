package mail

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/cermuel/outpost/api"
)

type ResendMailer struct {
	from   string
	apiKey string
	client *http.Client
}

type ResendResponse struct {
	Id string `json:"id"`
}

func NewResendMailer(apiKey string, from string) *ResendMailer {
	return &ResendMailer{
		client: &http.Client{Timeout: 10 * time.Second},
		apiKey: apiKey,
		from:   from,
	}
}

type resendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html,omitempty"`
	Text    string   `json:"text,omitempty"`
}

func (w *ResendMailer) Send(ctx context.Context, email Email) error {

	headers := []map[string]string{
		{"Authorization": "Bearer " + w.apiKey},
		{"Content-Type": "application/json"},
	}

	res, err := api.NewPost[ResendResponse](ctx, "https://api.resend.com/emails", resendRequest{
		From:    w.from,
		To:      []string{email.To},
		Subject: email.Subject,
		HTML:    email.HTML,
		Text:    email.Text,
	}, api.RequestOptions{MaxRetries: 3, Headers: &headers})

	if err != nil {
		return fmt.Errorf("Error sending email: %w", err)
	}

	if res.StatusCode >= 300 {
		return &SendError{Status: res.StatusCode}
	}

	return nil
}
