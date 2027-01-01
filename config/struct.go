package config

import (
	"net/url"
	"time"
)

type Config struct {
	App         AppConfig
	Cors        CorsConfig
	Maintenance MaintenanceConfig
	Database    DatabaseConfig
	Mail        MailConfig
	Auth        AuthConfig
	Cloudinary  CloudinaryConfig
	Turnstile   TurnstileConfig
}

type AppConfig struct {
	GinMode     string
	Port        string
	BaseUrl     *url.URL
	AppEnv      string
	LogLevel    string
	FrontendUrl string
	OTPSecret   string
}

type CorsConfig struct {
	Origins []string
}

type MaintenanceConfig struct {
	Mode       bool
	SlowCutoff time.Duration
}

type DatabaseConfig struct {
	URL   string
	Redis string
}

type MailConfig struct {
	ResendApiKey string
	From         string
}

type AuthConfig struct {
	JWTSecret string
}

type TurnstileConfig struct {
	SecretKey string
}

type CloudinaryConfig struct {
	CloudName string
	APIKey    string
	APISecret string
}
