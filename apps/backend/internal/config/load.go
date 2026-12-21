package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/viper"
	"github.com/subosito/gotenv"
	"go.yaml.in/yaml/v3"
)

var envReference = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)
var referenceWithDefault = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*):-([^{}]+)\}$`)

var sensitiveFields = map[string]struct{}{
	"database.dsn":          {},
	"llm.api_key":           {},
	"wechat.app_secret":     {},
	"tavily.api_key":        {},
	"images.api_key":        {},
	"rag.embedding.api_key": {},
	"r2.access_key_id":      {},
	"r2.secret_access_key":  {},
}

type envReferences map[string]string

func (refs envReferences) describe(field string) string {
	if name := refs[field]; name != "" {
		return field + " (${" + name + "})"
	}
	return field
}

func Load(path string) (Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	if err := singleYAMLDocument(content); err != nil {
		return Config{}, err
	}

	v := viper.New()
	v.SetConfigType("yaml")
	v.SetDefault("quiz.task_concurrency", 3)
	v.SetDefault("quiz.report_concurrency", 3)
	v.AllowEmptyEnv(true)
	if err := v.ReadConfig(bytes.NewReader(content)); err != nil {
		return Config{}, fmt.Errorf("decode config: YAML must use string keys without duplicates")
	}
	envPath := filepath.Join(filepath.Dir(path), ".env")
	localEnv, err := gotenv.Read(envPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// The parser can include the original line, which may contain a secret.
		return Config{}, fmt.Errorf("read %s: file is unreadable or has invalid .env syntax", envPath)
	}
	refs, err := bindEnvironment(v, localEnv)
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.UnmarshalExact(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config fields: %w", err)
	}
	if err := cfg.validate(refs); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func singleYAMLDocument(content []byte) error {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("decode config YAML: %w", err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("config must be a YAML mapping")
	}
	if err := decoder.Decode(&document); err != io.EOF {
		return fmt.Errorf("config must contain exactly one YAML document")
	}
	return nil
}

func bindEnvironment(v *viper.Viper, localEnv gotenv.Env) (envReferences, error) {
	refs := make(envReferences)
	for field := range sensitiveFields {
		if raw := v.Get(field); raw != nil {
			if value, ok := raw.(string); !ok || !envReference.MatchString(value) {
				return nil, fmt.Errorf("%s must use a single ${VARIABLE} reference", field)
			}
		}
	}
	keys := v.AllKeys()
	slices.Sort(keys)
	for _, field := range keys {
		_, sensitive := sensitiveFields[field]
		raw, _ := v.Get(field).(string)
		match := envReference.FindStringSubmatch(raw)
		var fallback string
		if match == nil && (field == "http.address" || field == "quiz.task_concurrency" || field == "quiz.report_concurrency") {
			match = referenceWithDefault.FindStringSubmatch(raw)
			if match != nil {
				fallback = match[2]
			}
		}
		if match == nil {
			if sensitive || strings.Contains(raw, "${") {
				return nil, fmt.Errorf("%s must use a single ${VARIABLE} reference", field)
			}
			continue
		}

		name := match[1]
		refs[field] = name
		if err := v.BindEnv(field, name); err != nil {
			return nil, fmt.Errorf("bind %s: %w", refs.describe(field), err)
		}
		if _, set := os.LookupEnv(name); set {
			continue
		}
		value, set := localEnv[name]
		if !set && fallback != "" {
			value = fallback
		} else if !set && !sensitive {
			return nil, fmt.Errorf("%s references an unset environment variable", refs.describe(field))
		}
		// Resolve only explicit YAML references and avoid modifying process-wide env.
		v.Set(field, value)
	}
	return refs, nil
}
