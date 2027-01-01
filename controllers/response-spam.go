package controllers

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/gin-gonic/gin"
)

const (
	ReasonSpamDetected       = "spam_detected"
	ReasonCaptchaRequired    = "captcha_required"
	ReasonCaptchaFailed      = "captcha_failed"
	ReasonCaptchaUnavailable = "captcha_unavailable"
)

func trapped(c *gin.Context, payload dto.SubmitResponsePayload) bool {
	if payload.Trap == "" {
		return false
	}
	respondReason(c, http.StatusUnprocessableEntity, "We couldn't send your answers, Please try again", ReasonSpamDetected)
	return true
}

func (rc *ResponseController) passesCaptcha(c *gin.Context, settings json.RawMessage, token string) bool {
	if !helpers.ParseFormSettings(settings).RequireCaptcha {
		return true
	}
	if !rc.turnstile.Enabled() {
		log.Printf("Form requires a captcha but TURNSTILE_SECRET_KEY is not set")
		return true
	}
	if token == "" {
		respondReason(c, http.StatusUnprocessableEntity, "Please confirm you're human", ReasonCaptchaRequired)
		return false
	}
	passed, err := rc.turnstile.Verify(c.Request.Context(), token)
	if err != nil {
		log.Printf("%s", err)
		respondReason(c, http.StatusBadGateway, "We couldn't check you're human, Please try again", ReasonCaptchaUnavailable)
		return false
	}
	if !passed {
		respondReason(c, http.StatusUnprocessableEntity, "That check didn't work, Please try again", ReasonCaptchaFailed)
		return false
	}
	return true
}
