package helpers

import (
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

const ipv6NetworkBits = 64

func RateLimitKey(c *gin.Context) string {
	return services.HashToken(clientNetwork(ClientIP(c)))
}

func clientNetwork(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	network, err := addr.WithZone("").Prefix(ipv6NetworkBits)
	if err != nil {
		return ip
	}
	return network.String()
}

func RespondRateLimited(c *gin.Context, message string, retryAfter time.Duration) {
	seconds := strconv.Itoa(max(1, int(math.Ceil(retryAfter.Seconds()))))
	c.Header("Retry-After", seconds)
	c.AbortWithStatusJSON(http.StatusTooManyRequests, dto.ErrorResponse{
		Error:   message,
		Details: map[string]string{"reason": "rate_limited", "retry_after": seconds},
	})
}
