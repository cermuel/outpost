package helpers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

const MaxAnswersBytes = 1 << 20

func FormIsOpen(status string, closesAt *time.Time) bool {
	return status == string(model.Published) && (closesAt == nil || closesAt.After(time.Now()))
}

func IsJSONObject(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage
	return json.Unmarshal(raw, &obj) == nil && obj != nil
}

func LimitBody(c *gin.Context, max int64) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max)
}

func IsBodyTooLarge(err error) bool {
	var tooBig *http.MaxBytesError
	return errors.As(err, &tooBig)
}

func UUIDParam(c *gin.Context, name string, notFound string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, dto.ErrorResponse{Error: notFound})
		return uuid.Nil(), false
	}
	return id, true
}

func ParseUUIDs(raw []string) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		if id, err := uuid.Parse(s); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func BuildResponseMeta(c *gin.Context, m dto.ClientMeta) json.RawMessage {
	meta := map[string]any{}
	set := func(k, v string) {
		if v != "" {
			meta[k] = v
		}
	}
	set("timezone", m.Timezone)
	set("locale", m.Locale)
	set("device", m.Device)
	set("screen", m.Screen)
	set("ref", m.Ref)
	set("client_id", m.ClientID)
	set("utm_source", m.UtmSource)
	set("utm_medium", m.UtmMedium)
	set("utm_campaign", m.UtmCampaign)
	set("utm_term", m.UtmTerm)
	set("utm_content", m.UtmContent)
	if len(m.PageTimes) > 0 {
		meta["page_times"] = m.PageTimes
	}

	set("user_agent", UserAgent(c))
	set("country", c.GetHeader("CF-IPCountry"))
	set("ip_hash", services.HashToken(ClientIP(c)))
	set("respondent", RespondentKey(c))

	raw, _ := json.Marshal(meta)
	return raw
}

func PageMeta(page, limit int, total int64) dto.Meta {
	hasMore := int64(page*limit) < total
	return dto.Meta{Page: &page, Limit: limit, Total: &total, HasMore: &hasMore}
}
