package mail

type Email struct {
	To             string
	Subject        string
	HTML           string
	Text           string
	IdempotencyKey string
	// SenderName replaces the display name of the configured from address.
	SenderName  string
	Attachments []Attachment
}

type Attachment struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}
