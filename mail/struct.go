package mail

type Email struct {
	To             string
	Subject        string
	HTML           string
	Text           string
	IdempotencyKey string
	// SenderName replaces the display name of the configured from address.
	SenderName string
}
