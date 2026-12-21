package config

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"wood-learn/backend/internal/module/knowledge"
)

type Config struct {
	App  AppConfig `mapstructure:"app"`
	HTTP struct {
		Address string `mapstructure:"address"`
	} `mapstructure:"http"`
	Quiz      Quiz      `mapstructure:"quiz"`
	Knowledge Knowledge `mapstructure:"knowledge"`
	RAG       RAG       `mapstructure:"rag"`
	Images    Images    `mapstructure:"images"`
	R2        R2        `mapstructure:"r2"`
	Tavily    Tavily    `mapstructure:"tavily"`
	WeChat    WeChat    `mapstructure:"wechat"`
	LLM       LLM       `mapstructure:"llm"`
	Database  Database  `mapstructure:"database"`
}

type Quiz struct {
	TaskConcurrency   int `mapstructure:"task_concurrency"`
	ReportConcurrency int `mapstructure:"report_concurrency"`
}

type AppConfig struct {
	Name      string `mapstructure:"name"`
	LogLevel  string `mapstructure:"log_level"`
	LogFormat string `mapstructure:"log_format"`
}

func (cfg *AppConfig) validate() error {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.LogLevel = strings.ToLower(strings.TrimSpace(cfg.LogLevel))
	cfg.LogFormat = strings.ToLower(strings.TrimSpace(cfg.LogFormat))
	switch cfg.LogLevel {
	case "", "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("app.log_level must be debug, info, warn or error")
	}
	switch cfg.LogFormat {
	case "", "text", "json":
	default:
		return fmt.Errorf("app.log_format must be text or json")
	}
	return nil
}

type Database struct {
	DSN string `mapstructure:"dsn"`
}

type LLM struct {
	Provider string        `mapstructure:"provider"`
	BaseURL  string        `mapstructure:"base_url"`
	Model    string        `mapstructure:"model"`
	Timeout  time.Duration `mapstructure:"timeout"`
	APIKey   string        `mapstructure:"api_key"`
}

type Knowledge struct {
	MaxDocuments int           `mapstructure:"max_documents_per_user"`
	Timeout      time.Duration `mapstructure:"parse_timeout"`
}

type RAG struct {
	Timeout   time.Duration `mapstructure:"timeout"`
	Embedding struct {
		BaseURL    string `mapstructure:"base_url"`
		Model      string `mapstructure:"model"`
		Dimensions int    `mapstructure:"dimensions"`
		APIKey     string `mapstructure:"api_key"`
	} `mapstructure:"embedding"`
}

func (cfg RAG) validate() error {
	if cfg.Timeout <= 0 || cfg.Timeout > 2*time.Minute {
		return fmt.Errorf("rag.timeout must be positive and at most 2m")
	}
	if strings.TrimSpace(cfg.Embedding.Model) == "" || cfg.Embedding.Dimensions != knowledge.EmbeddingDimensions {
		return fmt.Errorf("rag.embedding requires a model and dimensions equal to %d", knowledge.EmbeddingDimensions)
	}
	if err := validateEndpoint("rag.embedding.base_url", cfg.Embedding.BaseURL); err != nil {
		return err
	}
	return nil
}

type Images struct {
	Endpoint      string        `mapstructure:"endpoint"`
	Model         string        `mapstructure:"model"`
	Size          string        `mapstructure:"size"`
	Timeout       time.Duration `mapstructure:"timeout"`
	Concurrency   int           `mapstructure:"concurrency"`
	DailyLimit    int           `mapstructure:"daily_limit"`
	DownloadHosts []string      `mapstructure:"download_hosts"`
	APIKey        string        `mapstructure:"api_key"`
}

type R2 struct {
	AccountID       string        `mapstructure:"account_id"`
	Bucket          string        `mapstructure:"bucket"`
	Endpoint        string        `mapstructure:"endpoint"`
	KeyPrefix       string        `mapstructure:"key_prefix"`
	Timeout         time.Duration `mapstructure:"timeout"`
	AccessKeyID     string        `mapstructure:"access_key_id"`
	SecretAccessKey string        `mapstructure:"secret_access_key"`
}

func (cfg R2) APIEndpoint() string {
	if cfg.Endpoint != "" {
		return strings.TrimRight(cfg.Endpoint, "/")
	}
	return "https://" + cfg.AccountID + ".r2.cloudflarestorage.com"
}

type Tavily struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
	APIKey  string        `mapstructure:"api_key"`
}

type WeChat struct {
	AppID      string        `mapstructure:"app_id"`
	Endpoint   string        `mapstructure:"code_to_session_url"`
	Timeout    time.Duration `mapstructure:"timeout"`
	SessionTTL time.Duration `mapstructure:"session_ttl"`
	AppSecret  string        `mapstructure:"app_secret"`
}

var (
	providerName = regexp.MustCompile("^[a-z][a-z0-9_-]*$")
	r2AccountID  = regexp.MustCompile("^[a-fA-F0-9]{32}$")
)

func (cfg *Config) validate(refs envReferences) error {
	if cfg.Quiz.TaskConcurrency < 1 {
		return fmt.Errorf("%s must be positive", refs.describe("quiz.task_concurrency"))
	}
	if cfg.Quiz.ReportConcurrency < 1 {
		return fmt.Errorf("%s must be positive", refs.describe("quiz.report_concurrency"))
	}
	if err := cfg.App.validate(); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.HTTP.Address) == "" {
		return fmt.Errorf("%s is required", refs.describe("http.address"))
	}
	if _, _, err := net.SplitHostPort(cfg.HTTP.Address); err != nil {
		return fmt.Errorf("http.address must contain a host and port")
	}
	for _, credential := range []struct{ field, value string }{
		{"database.dsn", cfg.Database.DSN},
		{"llm.api_key", cfg.LLM.APIKey},
		{"wechat.app_secret", cfg.WeChat.AppSecret},
		{"tavily.api_key", cfg.Tavily.APIKey},
		{"rag.embedding.api_key", cfg.RAG.Embedding.APIKey},
		{"images.api_key", cfg.Images.APIKey},
		{"r2.access_key_id", cfg.R2.AccessKeyID},
		{"r2.secret_access_key", cfg.R2.SecretAccessKey},
	} {
		if strings.TrimSpace(credential.value) == "" {
			return fmt.Errorf("%s is required", refs.describe(credential.field))
		}
	}
	db, err := pgx.ParseConfig(cfg.Database.DSN)
	if err != nil || db.Database == "" {
		return fmt.Errorf("%s must be a valid PostgreSQL DSN with a database name", refs.describe("database.dsn"))
	}
	if err := cfg.LLM.validate(); err != nil {
		return err
	}
	if cfg.Knowledge.Timeout <= 0 || cfg.Knowledge.Timeout > time.Minute {
		return fmt.Errorf("knowledge.parse_timeout must be a positive duration up to 1m")
	}
	if cfg.Knowledge.MaxDocuments < 1 {
		return fmt.Errorf("knowledge.max_documents_per_user must be positive")
	}
	if err := cfg.RAG.validate(); err != nil {
		return err
	}
	if err := cfg.Images.validate(); err != nil {
		return err
	}
	cfg.R2.AccountID = strings.TrimSpace(cfg.R2.AccountID)
	cfg.R2.Bucket = strings.TrimSpace(cfg.R2.Bucket)
	cfg.R2.Endpoint = strings.TrimSpace(cfg.R2.Endpoint)
	cfg.R2.KeyPrefix = strings.TrimSpace(cfg.R2.KeyPrefix)
	if err := cfg.R2.validate(); err != nil {
		return err
	}
	if cfg.Tavily.Timeout <= 0 || cfg.Tavily.Timeout > time.Minute {
		return fmt.Errorf("tavily.timeout must be a positive duration up to 1m")
	}
	if err := validateEndpoint("tavily.base_url", cfg.Tavily.BaseURL); err != nil {
		return err
	}
	return cfg.WeChat.validate()
}

func (cfg LLM) validate() error {
	if !providerName.MatchString(cfg.Provider) {
		return fmt.Errorf("llm.provider must start with a lowercase letter and contain lowercase letters, digits, underscores or dashes")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return fmt.Errorf("llm.model is required")
	}
	if cfg.Timeout <= 0 || cfg.Timeout > 10*time.Minute {
		return fmt.Errorf("llm.timeout must be a positive duration up to 10m")
	}
	return validateEndpoint("llm.base_url", cfg.BaseURL)
}

func (cfg R2) validate() error {
	if cfg.Bucket == "" {
		return fmt.Errorf("r2.bucket is required")
	}
	if cfg.AccountID == "" && cfg.Endpoint == "" {
		return fmt.Errorf("r2.account_id or r2.endpoint is required")
	}
	if cfg.Endpoint == "" && !r2AccountID.MatchString(cfg.AccountID) {
		return fmt.Errorf("r2.account_id must be a 32-character hexadecimal Cloudflare account ID")
	}
	if cfg.Endpoint != "" {
		if err := validateEndpoint("r2.endpoint", cfg.Endpoint); err != nil {
			return err
		}
	}
	if cfg.Timeout <= 0 || cfg.Timeout > 2*time.Minute {
		return fmt.Errorf("r2.timeout must be a positive duration up to 2m")
	}
	return nil
}

func (cfg Images) validate() error {
	if cfg.Timeout <= 0 || cfg.Timeout > 2*time.Minute {
		return fmt.Errorf("images.timeout must be a positive duration up to 2m")
	}
	if cfg.Model == "" || cfg.Size == "" || len(cfg.DownloadHosts) == 0 {
		return fmt.Errorf("images.model, images.size and images.download_hosts are required")
	}
	if cfg.Concurrency < 1 || cfg.Concurrency > 10 || cfg.DailyLimit < 1 {
		return fmt.Errorf("images.concurrency must be between 1 and 10 and images.daily_limit must be positive")
	}
	return validateEndpoint("images.endpoint", cfg.Endpoint)
}

func (cfg WeChat) validate() error {
	if strings.TrimSpace(cfg.AppID) == "" {
		return fmt.Errorf("wechat.app_id is required")
	}
	if cfg.Timeout <= 0 || cfg.Timeout > time.Minute {
		return fmt.Errorf("wechat.timeout must be a positive duration up to 1m")
	}
	if cfg.SessionTTL < time.Second || cfg.SessionTTL > 90*24*time.Hour || cfg.SessionTTL%time.Second != 0 {
		return fmt.Errorf("wechat.session_ttl must be between 1s and 2160h in whole seconds")
	}
	return validateEndpoint("wechat.code_to_session_url", cfg.Endpoint)
}

func validateEndpoint(field, value string) error {
	endpoint, err := url.Parse(value)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.ForceQuery ||
		endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return fmt.Errorf("%s must be an absolute URL without credentials, query or fragment", field)
	}
	if endpoint.Scheme != "https" {
		host := endpoint.Hostname()
		if endpoint.Scheme != "http" || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
			return fmt.Errorf("%s must use HTTPS; HTTP is supported for loopback endpoints", field)
		}
	}
	return nil
}
