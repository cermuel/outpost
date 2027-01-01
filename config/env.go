package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func generateError(err string) (Config, error) {
	return Config{}, fmt.Errorf("%s", err)
}

func Load() (Config, error) {
	if os.Getenv("APP_ENV") != "production" {
		if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Config{}, fmt.Errorf("load .env: %w", err)
		}
	}

	appEnv := getEnv("APP_ENV", "development")
	if !slices.Contains([]string{"development", "production"}, appEnv) {
		return generateError("APP_ENV must be either development or production")
	}
	defaultGinMode := gin.DebugMode
	if appEnv == "production" {
		defaultGinMode = gin.ReleaseMode
	}

	maintenance, maintenanceErr := strconv.ParseBool(getEnv("MAINTENANCE_MODE", "false"))
	if maintenanceErr != nil {
		return Config{}, maintenanceErr
	}

	port, portErr := strconv.Atoi(getEnv("PORT", "8080"))
	if portErr != nil {
		return Config{}, portErr
	}
	if port < 1 || port > 65535 {
		return generateError("PORT must be between 1 and 65535")
	}

	slowCutoff, slowCutoffErr := strconv.Atoi(getEnv("SLOW_CUTOFF", "5"))
	if slowCutoffErr != nil {
		return Config{}, slowCutoffErr
	}

	database := getEnv("DATABASE_URL", "")
	if database == "" {
		return generateError("DATABASE_URL is missing")
	}

	redis := getEnv("REDIS_URL", "")
	if redis == "" {
		return generateError("REDIS_URL is missing")
	}

	logLevel := getEnv("LOG_LEVEL", "info")

	resend := getEnv("RESEND_API_KEY", "")
	if resend == "" {
		return generateError("RESEND_API_KEY is missing")
	} else {
		startsWith := strings.Split(resend, "_")[0]
		if startsWith != "re" {
			return generateError("Invalid RESEND_API_KEY")
		}
	}

	mailFrom := getEnv("MAIL_FROM", "")
	if mailFrom == "" {
		return generateError("MAIL_FROM is missing")
	}

	frontendUrl := getEnv("FRONTEND_URL", "")
	if frontendUrl == "" {
		return generateError("FRONTEND_URL is missing")
	}

	jwtSecret := getEnv("JWT_SECRET", "")
	if jwtSecret == "" {
		return generateError("JWT_SECRET is missing")
	}

	otpSecret := getEnv("OTP_SECRET", "")
	if otpSecret == "" {
		return generateError("OTP_SECRET is missing")
	}

	cloudinaryCloudname := getEnv("CLOUDINARY_CLOUD_NAME", "")
	if cloudinaryCloudname == "" {
		return generateError("CLOUDINARY_CLOUD_NAME is missing")
	}

	cloudinaryApiKey := getEnv("CLOUDINARY_API_KEY", "")
	if cloudinaryApiKey == "" {
		return generateError("CLOUDINARY_API_KEY is missing")
	}

	cloudinaryApiSecret := getEnv("CLOUDINARY_API_SECRET", "")
	if cloudinaryApiSecret == "" {
		return generateError("CLOUDINARY_API_SECRET is missing")
	}

	baseUrl, baseUrlErr := url.Parse(getEnv("BASE_URL", "http://localhost:"+strconv.Itoa(port)))
	if baseUrlErr != nil || (baseUrl.Scheme != "http" && baseUrl.Scheme != "https") || baseUrl.Host == "" {
		baseUrlErr = fmt.Errorf("must be a full URL like https://example.com, but got %s", baseUrl)
		return Config{}, baseUrlErr
	}
	baseUrl.Path = strings.TrimRight(baseUrl.Path, "/")

	return Config{
			App: AppConfig{
				GinMode:     getEnv("GIN_MODE", defaultGinMode),
				Port:        strconv.Itoa(port),
				BaseUrl:     baseUrl,
				LogLevel:    logLevel,
				FrontendUrl: frontendUrl,
				OTPSecret:   otpSecret,
			},
			Cors: CorsConfig{
				Origins: strings.Split(getEnv("ORIGINS", ""), ","),
			},
			Maintenance: MaintenanceConfig{
				Mode:       maintenance,
				SlowCutoff: time.Duration(slowCutoff),
			},
			Database:   DatabaseConfig{URL: database, Redis: redis},
			Mail:       MailConfig{ResendApiKey: resend, From: mailFrom},
			Auth:       AuthConfig{JWTSecret: jwtSecret},
			Cloudinary: CloudinaryConfig{APIKey: cloudinaryApiKey, APISecret: cloudinaryApiSecret, CloudName: cloudinaryCloudname},
			Turnstile:  TurnstileConfig{SecretKey: getEnv("TURNSTILE_SECRET_KEY", "")},
		},
		nil
}

func getEnv(key string, fallback string) (value string) {
	value = os.Getenv(key)

	if value == "" {
		value = fallback
	}
	return value
}
