package mail

import (
	"bytes"
	_ "embed"
	"html/template"
)

//go:embed templates/reset-mail.html
var resetHTML string

var resetTmpl = template.Must(template.New("reset").Parse(resetHTML))

type ResetPasswordData struct {
	Email     string
	ResetURL  string
	ExpiresIn string
	Year      int
}

func RenderResetPassword(d ResetPasswordData) (string, error) {
	var buf bytes.Buffer
	if err := resetTmpl.Execute(&buf, d); err != nil {
		return "", err
	}
	return buf.String(), nil
}

//go:embed templates/workspace-invite-mail.html
var inviteHTML string

var inviteTmpl = template.Must(template.New("invite").Parse(inviteHTML))

type WorkspaceInviteData struct {
	InviterName   string
	WorkspaceName string
	Email         string
	InviteURL     string
	ExpiresIn     string
	Year          int
}

func RenderWorkspaceInvite(data WorkspaceInviteData) (string, error) {
	var buf bytes.Buffer
	if err := inviteTmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

//go:embed templates/otp-mail.html
var otpHTML string

var otpTmpl = template.Must(template.New("otp").Parse(otpHTML))

type OTPMailData struct {
	Email     string
	Code      string
	ExpiresIn string
	Year      int
}

func RenderOTP(d OTPMailData) (string, error) {
	var buf bytes.Buffer
	if err := otpTmpl.Execute(&buf, d); err != nil {
		return "", err
	}
	return buf.String(), nil
}

//go:embed templates/export-mail.html
var exportHTML string

var exportTmpl = template.Must(template.New("export").Parse(exportHTML))

type ExportMailData struct {
	FormTitle string
	Count     int
	Year      int
}

func RenderExport(d ExportMailData) (string, error) {
	var buf bytes.Buffer
	if err := exportTmpl.Execute(&buf, d); err != nil {
		return "", err
	}
	return buf.String(), nil
}
