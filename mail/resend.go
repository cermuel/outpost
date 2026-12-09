package mail

import (
	"context"
	"fmt"
	"net/http"
	netmail "net/mail"
	"strings"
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
	From        string       `json:"from"`
	To          []string     `json:"to"`
	Subject     string       `json:"subject"`
	HTML        string       `json:"html,omitempty"`
	Text        string       `json:"text,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

func (w *ResendMailer) Send(ctx context.Context, email Email) error {

	headers := []map[string]string{
		{"Authorization": "Bearer " + w.apiKey},
		{"Content-Type": "application/json"},
	}

	if email.IdempotencyKey != "" {
		headers = append(headers, map[string]string{"Idempotency-Key": email.IdempotencyKey})
	}

	res, err := api.NewPost[ResendResponse](ctx, "https://api.resend.com/emails", resendRequest{
		From:        w.sender(email.SenderName),
		To:          []string{email.To},
		Subject:     email.Subject,
		HTML:        email.HTML,
		Text:        email.Text,
		Attachments: email.Attachments,
	}, api.RequestOptions{MaxRetries: 3, Headers: &headers})

	if err != nil {
		return fmt.Errorf("Error sending email: %w", err)
	}

	if res.StatusCode >= 300 {
		return &SendError{Status: res.StatusCode}
	}

	return nil
}

// sender keeps the configured from address and swaps in a custom display
// name. Falls back to the configured value if it can't be parsed.
func (w *ResendMailer) sender(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return w.from
	}

	addr, err := netmail.ParseAddress(w.from)
	if err != nil {
		return w.from
	}

	return (&netmail.Address{Name: name, Address: addr.Address}).String()
}
