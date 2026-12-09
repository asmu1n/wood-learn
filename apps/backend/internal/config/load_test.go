package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadBindsOnlyReferencedEnvironmentVariables(t *testing.T) {
	t.Setenv("HTTP_ADDR", "127.0.0.1:9555")
	t.Setenv("APP_HTTP_ADDRESS", "127.0.0.1:9666")
	t.Setenv("POSTGRES_DSN", "unreferenced-dsn")
	t.Setenv("SILICONFLOW_API_KEY", "unreferenced-model-key")
	for _, name := range []string{"WOOD_TEST_DATABASE_DSN", "WOOD_TEST_MODEL_KEY"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}

	path := writeConfig(t, baseTestConfig)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Address != "127.0.0.1:8080" || cfg.Database.DSN != "" || cfg.LLM.APIKey != "" {
		t.Fatal("an unreferenced environment variable overrode the YAML")
	}

	dsn := "learn:p#q:\"u@(localhost)/learn\n"
	t.Setenv("WOOD_TEST_DATABASE_DSN", dsn)
	t.Setenv("WOOD_TEST_MODEL_KEY", "fixture-key")
	t.Setenv("WOOD_TEST_STORAGE_ID", "fixture-storage-id")
	t.Setenv("WOOD_TEST_STORAGE_KEY", "fixture-storage-key")
	t.Setenv("WOOD_TEST_DOC_COUNT", "25")
	text := strings.Replace(baseTestConfig, "127.0.0.1:8080", "${HTTP_ADDR}", 1)
	text = strings.Replace(text, "max_documents_per_user: 10", "max_documents_per_user: \"${WOOD_TEST_DOC_COUNT}\"", 1)
	cfg, err = Load(writeConfig(t, text+storageTestConfig))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Address != "127.0.0.1:9555" || cfg.Database.DSN != dsn || cfg.LLM.APIKey != "fixture-key" {
		t.Fatal("the declared environment fields were not injected verbatim")
	}
	if cfg.Knowledge.MaxDocuments != 25 || cfg.LLM.Timeout != 2*time.Second {
		t.Fatal("the integer environment reference or YAML duration was not decoded")
	}
	if !cfg.R2.Configured() || cfg.R2.AccessKeyID != "fixture-storage-id" || cfg.R2.SecretAccessKey != "fixture-storage-key" {
		t.Fatal("R2 credentials were not injected")
	}
}

func TestLoadValidatesResolvedCredentials(t *testing.T) {
	t.Setenv("WOOD_TEST_DATABASE_DSN", "")
	t.Setenv("WOOD_TEST_MODEL_KEY", "fixture-key-never-in-error")
	t.Setenv("WOOD_TEST_STORAGE_ID", "")
	t.Setenv("WOOD_TEST_STORAGE_KEY", "")
	_, err := Load(writeConfig(t, baseTestConfig))
	if err == nil || !strings.Contains(err.Error(), "database.dsn (${WOOD_TEST_DATABASE_DSN}) is required") ||
		strings.Contains(err.Error(), "fixture-key-never-in-error") {
		t.Fatalf("unexpected missing DSN error: %v", err)
	}

	t.Setenv("WOOD_TEST_MODEL_KEY", "")
	cfg, err := Load(writeConfig(t, baseTestConfig+storageTestConfig))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.DSN != "" || cfg.LLM.APIKey != "" || cfg.R2.Configured() {
		t.Fatal("empty environment variables did not keep credentials unset")
	}

	t.Setenv("WOOD_TEST_DATABASE_DSN", "fixture-dsn-never-in-error")
	_, err = Load(writeConfig(t, baseTestConfig))
	if err == nil || !strings.Contains(err.Error(), "llm.api_key (${WOOD_TEST_MODEL_KEY}) is required") ||
		strings.Contains(err.Error(), "fixture-dsn-never-in-error") {
		t.Fatalf("unexpected missing model key error: %v", err)
	}
}

func TestLoadListenAddressDefaultsToLoopback(t *testing.T) {
	const key = "WOOD_TEST_LAN_LISTEN"
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	path := writeConfig(t, strings.Replace(baseTestConfig, "127.0.0.1:8080", "${WOOD_TEST_LAN_LISTEN:-127.0.0.1:8080}", 1))
	for _, step := range []struct {
		address, dotenv, process string
	}{
		{address: "127.0.0.1:8080"},
		{address: "0.0.0.0:8080", dotenv: "0.0.0.0:8080"},
		{address: "127.0.0.1:9000", dotenv: "0.0.0.0:8080", process: "127.0.0.1:9000"},
	} {
		if step.dotenv != "" {
			if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".env"), []byte(key+"="+step.dotenv+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if step.process != "" {
			t.Setenv(key, step.process)
		}
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.HTTP.Address != step.address {
			t.Fatalf("listen address = %q, want %q", cfg.HTTP.Address, step.address)
		}
	}
}

func TestLoadUsesDotEnvOnlyForReferencedVariables(t *testing.T) {
	for _, name := range []string{"WOOD_TEST_DATABASE_DSN", "WOOD_TEST_MODEL_KEY", "WOOD_TEST_DOTENV_ADDR", "WOOD_TEST_DOTENV_UNUSED"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	yaml := strings.Replace(baseTestConfig, "127.0.0.1:8080", "${WOOD_TEST_DOTENV_ADDR}", 1)
	path := writeConfig(t, yaml)
	dotenv := filepath.Join(filepath.Dir(path), ".env")
	if err := os.WriteFile(dotenv, []byte("WOOD_TEST_DATABASE_DSN='dev:p#q$R@(localhost)/learn'\nWOOD_TEST_MODEL_KEY=local-model\nWOOD_TEST_DOTENV_ADDR=127.0.0.1:9090\nWOOD_TEST_DOTENV_UNUSED=ignored\n"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.DSN != "dev:p#q$R@(localhost)/learn" || cfg.LLM.APIKey != "local-model" || cfg.HTTP.Address != "127.0.0.1:9090" {
		t.Fatal(".env values did not resolve through the YAML references")
	}
	if _, set := os.LookupEnv("WOOD_TEST_DOTENV_ADDR"); set {
		t.Fatal(".env values leaked into the process environment")
	}

	t.Setenv("WOOD_TEST_DOTENV_ADDR", "127.0.0.1:9191")
	t.Setenv("WOOD_TEST_DATABASE_DSN", "")
	t.Setenv("WOOD_TEST_MODEL_KEY", "")
	cfg, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Address != "127.0.0.1:9191" || cfg.Database.DSN != "" || cfg.LLM.APIKey != "" {
		t.Fatal("process environment did not override .env")
	}
}

func TestLoadDoesNotExposeInvalidDotEnvContents(t *testing.T) {
	path := writeConfig(t, baseTestConfig)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".env"), []byte("INVALID LINE fixture-private-content\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "invalid .env syntax") || strings.Contains(err.Error(), "fixture-private-content") {
		t.Fatalf("unexpected .env error: %v", err)
	}
}

func TestLoadLoggingConfig(t *testing.T) {
	t.Setenv("WOOD_TEST_LOG_LEVEL", " WARN ")
	t.Setenv("WOOD_TEST_DATABASE_DSN", "")
	t.Setenv("WOOD_TEST_MODEL_KEY", "")
	cfg, err := Load(writeConfig(t, baseTestConfig+"\napp:\n  name: fixture\n  log_level: \"${WOOD_TEST_LOG_LEVEL}\"\n  log_format: JSON\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App != (AppConfig{Name: "fixture", LogLevel: "warn", LogFormat: "json"}) {
		t.Fatalf("unexpected logging config: %+v", cfg.App)
	}
	for _, field := range []string{"log_level", "log_format"} {
		_, err := Load(writeConfig(t, baseTestConfig+"\napp:\n  "+field+": invalid\n"))
		if err == nil || !strings.Contains(err.Error(), "app."+field) {
			t.Fatalf("expected validation of %s, got %v", field, err)
		}
	}
}

func TestLoadWeChatAppIDWithoutSecretInHealthMode(t *testing.T) {
	t.Setenv("WOOD_TEST_DATABASE_DSN", "")
	t.Setenv("WOOD_TEST_MODEL_KEY", "")
	t.Setenv("WOOD_TEST_WECHAT_SECRET", "")
	path := writeConfig(t, baseTestConfig+`
wechat:
  app_id: fixture-app
  app_secret: "${WOOD_TEST_WECHAT_SECRET}"
  code_to_session_url: "https://api.weixin.qq.com/sns/jscode2session"
  timeout: 10s
  session_ttl: 720h
`)
	cfg, err := Load(path)
	if err != nil || cfg.WeChat.AppID != "fixture-app" || cfg.WeChat.AppSecret != "" {
		t.Fatalf("expected health-only config with AppID and no secret, got error %v", err)
	}

	t.Setenv("WOOD_TEST_DATABASE_DSN", "fixture-dsn")
	t.Setenv("WOOD_TEST_MODEL_KEY", "fixture-model-key")
	_, err = Load(path)
	if err == nil || !strings.Contains(err.Error(), "wechat.app_secret (${WOOD_TEST_WECHAT_SECRET})") {
		t.Fatalf("expected missing AppSecret for quiz service, got %v", err)
	}

	t.Setenv("WOOD_TEST_WECHAT_SECRET", "fixture-wechat-secret")
	cfg, err = Load(path)
	if err != nil || cfg.WeChat.AppSecret != "fixture-wechat-secret" {
		t.Fatalf("expected AppSecret to be injected, got error %v", err)
	}
}

func TestLoadRejectsInvalidYAMLAndSecretReferences(t *testing.T) {
	const cleartext = "fixture-cleartext-never-in-error"
	for _, tc := range []struct {
		name string
		text string
		want string
	}{
		{"plaintext secret", strings.Replace(baseTestConfig, "${WOOD_TEST_MODEL_KEY}", cleartext, 1), "llm.api_key"},
		{"structured secret", strings.Replace(baseTestConfig, `"${WOOD_TEST_MODEL_KEY}"`, "{unexpected: "+cleartext+"}", 1), "llm.api_key"},
		{"partial interpolation", strings.Replace(baseTestConfig, "${WOOD_TEST_MODEL_KEY}", "prefix-${WOOD_TEST_MODEL_KEY}", 1), "llm.api_key"},
		{"scalar document", cleartext, "config must be a YAML mapping"},
		{"unknown field", strings.Replace(baseTestConfig, "parse_timeout", "parse_timeot", 1), "parse_timeot"},
		{"extra YAML document", baseTestConfig + "\n---\nhttp: {}\n", "exactly one YAML document"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tc.text))
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), cleartext) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

const baseTestConfig = `
http:
  address: "127.0.0.1:8080"
database:
  dsn: "${WOOD_TEST_DATABASE_DSN}"
llm:
  provider: fixture
  base_url: "https://example.com/v1"
  model: fixture-model
  timeout: 2s
  api_key: "${WOOD_TEST_MODEL_KEY}"
knowledge:
  max_documents_per_user: 10
  parse_timeout: 15s
  pdf_command: pdftotext
`

const storageTestConfig = `
r2:
  bucket: fixture-bucket
  endpoint: "https://example.com"
  timeout: 5s
  access_key_id: "${WOOD_TEST_STORAGE_ID}"
  secret_access_key: "${WOOD_TEST_STORAGE_KEY}"
`
