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
}

type AppConfig struct {
	GinMode     string
	Port        string
	BaseUrl     *url.URL
	AppEnv      string
	LogLevel    string
	FrontendUrl string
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
