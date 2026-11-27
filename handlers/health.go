package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type check struct {
	name     string
	critical bool
	ping     func(ctx context.Context) error
}

type checkResult struct {
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms,omitempty"`
}

type HealthHandler struct {
	checks []check
}

func NewHealthHandler(pool *pgxpool.Pool, rdb *redis.Client) *HealthHandler {
	return &HealthHandler{checks: []check{
		{name: "postgres", critical: true, ping: pool.Ping},
		{name: "redis", critical: false, ping: func(ctx context.Context) error {
			return rdb.Ping(ctx).Err()
		}},
	}}
}

func (h *HealthHandler) Live(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	results := make([]checkResult, len(h.checks))
	var wg sync.WaitGroup
	for i, chk := range h.checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			if err := chk.ping(ctx); err != nil {
				slog.Warn("health check failed", "check", chk.name, "error", err)
				results[i] = checkResult{Status: "error"}
				return
			}
			results[i] = checkResult{Status: "ok", LatencyMS: time.Since(start).Milliseconds()}
		}()
	}
	wg.Wait()

	status, code := "ok", http.StatusOK
	body := make(map[string]checkResult, len(h.checks))
	for i, chk := range h.checks {
		body[chk.name] = results[i]
		if chk.critical && results[i].Status != "ok" {
			status, code = "unavailable", http.StatusServiceUnavailable
		}
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(code, gin.H{"status": status, "checks": body})
}
