package model

import (
	"time"
	"uuid"
)

type FormLink struct {
	ID          uuid.UUID  `db:"id" json:"id"`
	FormID      uuid.UUID  `db:"form_id" json:"form_id"`
	Name        string     `db:"name" json:"name"`
	Ref         string     `db:"ref" json:"ref"`
	UtmSource   string     `db:"utm_source" json:"utm_source"`
	UtmMedium   string     `db:"utm_medium" json:"utm_medium"`
	UtmCampaign string     `db:"utm_campaign" json:"utm_campaign"`
	UtmTerm     string     `db:"utm_term" json:"utm_term"`
	UtmContent  string     `db:"utm_content" json:"utm_content"`
	CreatedBy   *uuid.UUID `db:"created_by" json:"created_by"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}
