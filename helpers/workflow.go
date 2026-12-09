package helpers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func AnswerValues(value any) []string {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		if s := strings.TrimSpace(v); s != "" {
			return []string{s}
		}
		return nil
	case float64:
		return []string{strconv.FormatFloat(v, 'f', -1, 64)}
	case bool:
		return []string{strconv.FormatBool(v)}
	case []any:
		var out []string
		for _, item := range v {
			out = append(out, AnswerValues(item)...)
		}
		return out
	case map[string]any:
		if url, ok := v["url"].(string); ok && url != "" {
			return []string{url}
		}
		b, _ := json.Marshal(v)
		return []string{string(b)}
	default:
		b, _ := json.Marshal(v)
		return []string{string(b)}
	}
}

func MatchCondition(value any, operator string, expected string) bool {
	values := AnswerValues(value)
	expected = strings.TrimSpace(expected)

	equals := func(v string) bool {
		return strings.EqualFold(v, expected)
	}

	contains := func(v string) bool {
		return strings.Contains(strings.ToLower(v), strings.ToLower(expected))
	}

	switch operator {
	case "is_empty":
		return len(values) == 0
	case "is_not_empty":
		return len(values) > 0
	case "eq":
		return slices.ContainsFunc(values, equals)
	case "neq":
		return !slices.ContainsFunc(values, equals)
	case "contains":
		return slices.ContainsFunc(values, contains)
	case "not_contains":
		return !slices.ContainsFunc(values, contains)
	case "gt", "gte", "lt", "lte":
		return matchNumber(values, operator, expected)
	default:
		return false
	}
}

func matchNumber(values []string, operator string, expected string) bool {
	target, err := strconv.ParseFloat(expected, 64)
	if err != nil {
		return false
	}

	return slices.ContainsFunc(values, func(v string) bool {
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return false
		}

		switch operator {
		case "gt":
			return n > target
		case "gte":
			return n >= target
		case "lt":
			return n < target
		default:
			return n <= target
		}
	})
}

func WaitDuration(amount int, unit string) (time.Duration, bool) {
	if amount <= 0 {
		return 0, false
	}

	switch unit {
	case "minutes":
		return time.Duration(amount) * time.Minute, true
	case "hours":
		return time.Duration(amount) * time.Hour, true
	case "days":
		return time.Duration(amount) * 24 * time.Hour, true
	default:
		return 0, false
	}
}

func WebhookURL(raw string) (string, bool) {
	target, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || target.Host == "" {
		return "", false
	}

	if target.Scheme != "https" {
		return "", false
	}

	return target.String(), true
}

var ErrBlockedAddress = errors.New("webhook address is not allowed")

var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("0.0.0.0/8"),
}

func BlockPrivateDial(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	ip = ip.Unmap()

	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return ErrBlockedAddress
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return ErrBlockedAddress
		}
	}
	return nil
}

func SignWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
