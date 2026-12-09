package dto

import "github.com/cermuel/outpost/model"

type FormLinkUTM struct {
	UtmSource   string `json:"utm_source" binding:"omitempty,max=100"`
	UtmMedium   string `json:"utm_medium" binding:"omitempty,max=100"`
	UtmCampaign string `json:"utm_campaign" binding:"omitempty,max=100"`
	UtmTerm     string `json:"utm_term" binding:"omitempty,max=100"`
	UtmContent  string `json:"utm_content" binding:"omitempty,max=100"`
}

type CreateFormLinkPayload struct {
	Name string `json:"name" binding:"required,min=1,max=100"`
	FormLinkUTM
}

type UpdateFormLinkPayload struct {
	Name string `json:"name" binding:"required,min=1,max=100"`
	FormLinkUTM
}

type LinkStats struct {
	Visitors  int `json:"visitors"`
	Started   int `json:"started"`
	Completed int `json:"completed"`
}

type FormLinkWithStats struct {
	model.FormLink
	Stats LinkStats `json:"stats"`
}

type InsightsLink struct {
	Ref       string `json:"ref"`
	Name      string `json:"name"`
	Visitors  int    `json:"visitors"`
	Started   int    `json:"started"`
	Completed int    `json:"completed"`
}
