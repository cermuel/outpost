package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type RequestOptions struct {
	MaxRetries int
	Headers    *[]map[string]string
}

type Response[T any] struct {
	Data       T
	StatusCode int
	Status     string
	Header     http.Header
	Request    *http.Request
}

func NewGet[T any](ctx context.Context, address string, options RequestOptions) (Response[T], error) {
	return WithRetry(ctx, 2, func() (Response[T], error) {
		client := &http.Client{Timeout: 10 * time.Second}
		var zero Response[T]

		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if reqErr != nil {
			return zero, fmt.Errorf("Error creating request: %w", reqErr)
		}

		if options.Headers != nil {
			if len(*options.Headers) > 0 {
				for _, header := range *options.Headers {
					for key, value := range header {
						req.Header.Add(key, value)
					}
				}
			}

		}

		res, resErr := client.Do(req)
		if resErr != nil {
			return zero, fmt.Errorf("Error creating response: %w", resErr)
		}
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			return zero, &ApiError{Status: res.StatusCode, RetryAfter: retryAfter(res.Header)}
		}

		var decoded T
		decodeErr := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&decoded)

		if decodeErr != nil {
			return zero, fmt.Errorf("Error decoding response from API: %w", decodeErr)
		}

		return Response[T]{
			Request:    res.Request,
			Header:     res.Header,
			StatusCode: res.StatusCode,
			Status:     res.Status,
			Data:       decoded,
		}, nil

	})

}

func NewPost[T any, K any](ctx context.Context, address string, body K, options RequestOptions) (Response[T], error) {
	return WithRetry(ctx, 2, func() (Response[T], error) {
		client := &http.Client{Timeout: 10 * time.Second}
		var zero Response[T]

		bodyParsed, parseErr := json.Marshal(body)

		if parseErr != nil {
			return zero, fmt.Errorf("Error parsing body: %w", parseErr)
		}

		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(bodyParsed))
		if reqErr != nil {
			return zero, fmt.Errorf("Error creating request: %w", reqErr)
		}

		if options.Headers != nil {
			if len(*options.Headers) > 0 {
				for _, header := range *options.Headers {
					for key, value := range header {
						req.Header.Add(key, value)
					}
				}
			}

		}

		res, resErr := client.Do(req)
		if resErr != nil {
			return zero, fmt.Errorf("Error creating response: %w", resErr)
		}
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			return zero, &ApiError{Status: res.StatusCode, RetryAfter: retryAfter(res.Header)}
		}

		var decoded T
		decodeErr := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&decoded)

		if decodeErr != nil {
			return zero, fmt.Errorf("Error decoding response from API: %w", decodeErr)
		}

		return Response[T]{
			Request:    res.Request,
			Header:     res.Header,
			StatusCode: res.StatusCode,
			Status:     res.Status,
			Data:       decoded,
		}, nil

	})

}

func NewDelete[T any](ctx context.Context, address string, options RequestOptions) (Response[T], error) {
	return WithRetry(ctx, 2, func() (Response[T], error) {
		client := &http.Client{Timeout: 10 * time.Second}
		var zero Response[T]

		req, reqErr := http.NewRequestWithContext(ctx, http.MethodDelete, address, nil)
		if reqErr != nil {
			return zero, fmt.Errorf("Error creating request: %w", reqErr)
		}

		if options.Headers != nil {
			for _, header := range *options.Headers {
				for key, value := range header {
					req.Header.Add(key, value)
				}
			}
		}

		res, resErr := client.Do(req)
		if resErr != nil {
			return zero, fmt.Errorf("Error creating response: %w", resErr)
		}
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
			return zero, &ApiError{Status: res.StatusCode, RetryAfter: retryAfter(res.Header)}
		}

		var decoded T
		if res.StatusCode != http.StatusNoContent {
			decodeErr := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&decoded)
			if decodeErr != nil {
				return zero, fmt.Errorf("Error decoding response from API: %w", decodeErr)
			}
		}

		return Response[T]{
			Request:    res.Request,
			Header:     res.Header,
			StatusCode: res.StatusCode,
			Status:     res.Status,
			Data:       decoded,
		}, nil
	})
}
