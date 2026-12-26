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

//go:embed templates/notification-mail.html
var notificationHTML string

var notificationTmpl = template.Must(template.New("notification").Parse(notificationHTML))

type NotificationMailData struct {
	Title         string
	Body          string
	URL           string
	WorkspaceName string
}

func RenderNotification(d NotificationMailData) (string, error) {
	var buf bytes.Buffer
	if err := notificationTmpl.Execute(&buf, d); err != nil {
		return "", err
	}
	return buf.String(), nil
}

//go:embed templates/notification-digest-mail.html
var digestHTML string

var digestTmpl = template.Must(template.New("digest").Parse(digestHTML))

type DigestMailItem struct {
	Title string
	Count int
	URL   string
}

type DigestMailData struct {
	WorkspaceName string
	Items         []DigestMailItem
	// More is how many groups were left out of Items.
	More int
	URL  string
}

func RenderDigest(d DigestMailData) (string, error) {
	var buf bytes.Buffer
	if err := digestTmpl.Execute(&buf, d); err != nil {
		return "", err
	}
	return buf.String(), nil
}
