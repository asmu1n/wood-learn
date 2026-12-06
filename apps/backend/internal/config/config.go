package config

import (
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	HTTP struct {
		Address string `yaml:"address"`
	} `yaml:"http"`
	LLM      LLM    `yaml:"llm"`
	MySQLDSN string `yaml:"-"`
}

type LLM struct {
	Provider string        `yaml:"provider"`
	BaseURL  string        `yaml:"base_url"`
	Model    string        `yaml:"model"`
	Timeout  time.Duration `yaml:"timeout"`
	APIKey   string        `yaml:"-"`
}

var providerName = regexp.MustCompile("^[a-z][a-z0-9_-]*$")

func Load(path string) (Config, error) {
	var cfg Config
	file, err := os.Open(path)
	if err != nil {
		return cfg, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("decode config: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return cfg, fmt.Errorf("config must contain exactly one YAML document")
	}
	if addr := os.Getenv("HTTP_ADDR"); addr != "" {
		cfg.HTTP.Address = addr
	}
	if cfg.HTTP.Address == "" {
		return cfg, fmt.Errorf("http.address is required")
	}
	if err := cfg.LLM.validate(); err != nil {
		return cfg, err
	}

	cfg.MySQLDSN = os.Getenv("MYSQL_DSN")
	cfg.LLM.APIKey = strings.TrimSpace(os.Getenv("SILICONFLOW_API_KEY"))
	if cfg.MySQLDSN == "" && cfg.LLM.APIKey != "" {
		return cfg, fmt.Errorf("MYSQL_DSN is required when SILICONFLOW_API_KEY is set")
	}
	if cfg.MySQLDSN != "" && cfg.LLM.APIKey == "" {
		return cfg, fmt.Errorf("SILICONFLOW_API_KEY is required when MYSQL_DSN is set")
	}
	return cfg, nil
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
	endpoint, err := url.Parse(cfg.BaseURL)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.ForceQuery ||
		endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return fmt.Errorf("llm.base_url must be an absolute URL without credentials, query or fragment")
	}
	if endpoint.Scheme != "https" {
		host := endpoint.Hostname()
		if endpoint.Scheme != "http" || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
			return fmt.Errorf("llm.base_url must use HTTPS; HTTP is supported for loopback endpoints")
		}
	}
	return nil
}
