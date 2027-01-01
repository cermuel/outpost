package model

type FormSettings struct {
	ResponseLimit        *int     `json:"response_limit"`
	ClosedMessage        string   `json:"closed_message"`
	OneResponsePerPerson bool     `json:"one_response_per_person"`
	HideBranding         bool     `json:"hide_branding"`
	RetentionDays        *int     `json:"retention_days"`
	RequireCaptcha       bool     `json:"require_captcha"`
	NotifyOnResponse     bool     `json:"notify_on_response"`
	NotifyEmails         []string `json:"notify_emails"`
}
