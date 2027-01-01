package api

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"
)

const (
	turnstileURL     = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	turnstileTimeout = 6 * time.Second
)

var turnstileRejections = []string{"missing-input-response", "invalid-input-response", "timeout-or-duplicate"}

type Turnstile struct {
	secret string
}

type turnstileRequest struct {
	Secret         string `json:"secret"`
	Response       string `json:"response"`
	IdempotencyKey string `json:"idempotency_key"`
}

type turnstileResult struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

func NewTurnstile(secret string) *Turnstile {
	return &Turnstile{secret: secret}
}

func (t *Turnstile) Enabled() bool {
	return t.secret != ""
}

func (t *Turnstile) Verify(parent context.Context, token string) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, turnstileTimeout)
	defer cancel()

	res, err := NewPost[turnstileResult](ctx, turnstileURL, turnstileRequest{
		Secret:         t.secret,
		Response:       token,
		IdempotencyKey: uuid.New().String(),
	}, RequestOptions{Headers: &[]map[string]string{{"Content-Type": "application/json"}}})
	if err != nil {
		return false, fmt.Errorf("Error verifying captcha: %w", err)
	}
	if res.Data.Success {
		return true, nil
	}
	for _, code := range res.Data.ErrorCodes {
		if !slices.Contains(turnstileRejections, code) {
			return false, fmt.Errorf("Error verifying captcha: %s", code)
		}
	}
	return false, nil
}
