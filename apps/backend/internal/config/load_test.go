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
	setTestCredentials(t)
	const dsn = "host=localhost dbname=learn user=learn password='p#q:$R'"
	t.Setenv("WOOD_TEST_DATABASE_DSN", dsn)
	path := writeConfig(t, baseTestConfig)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Address != "127.0.0.1:8080" || cfg.Database.DSN != dsn || cfg.LLM.APIKey != "fixture-model-key" {
		t.Fatal("an unreferenced environment value overrode the YAML")
	}

	t.Setenv("WOOD_TEST_DOC_COUNT", "25")
	text := strings.Replace(baseTestConfig, "127.0.0.1:8080", "${HTTP_ADDR}", 1)
	text = strings.Replace(text, "max_documents_per_user: 10", "max_documents_per_user: \"${WOOD_TEST_DOC_COUNT}\"", 1)
	cfg, err = Load(writeConfig(t, text))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Address != "127.0.0.1:9555" || cfg.Database.DSN != dsn || cfg.LLM.APIKey != "fixture-model-key" {
		t.Fatal("the declared environment fields were not injected verbatim")
	}
	if cfg.Knowledge.MaxDocuments != 25 || cfg.LLM.Timeout != 2*time.Second {
		t.Fatal("the integer environment reference or YAML duration was not decoded")
	}
	if cfg.R2.AccessKeyID != "fixture-storage-id" || cfg.R2.SecretAccessKey != "fixture-storage-key" {
		t.Fatal("R2 credentials were not injected")
	}
}

func TestLoadRequiresCredentialsForEveryModule(t *testing.T) {
	for _, tc := range []struct{ field, name string }{
		{"database.dsn", "WOOD_TEST_DATABASE_DSN"}, {"llm.api_key", "WOOD_TEST_MODEL_KEY"},
		{"wechat.app_secret", "WOOD_TEST_WECHAT_SECRET"}, {"tavily.api_key", "WOOD_TEST_TAVILY_KEY"},
		{"rag.embedding.api_key", "WOOD_TEST_EMBEDDING_KEY"}, {"images.api_key", "WOOD_TEST_IMAGES_KEY"},
		{"r2.access_key_id", "WOOD_TEST_STORAGE_ID"}, {"r2.secret_access_key", "WOOD_TEST_STORAGE_KEY"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			setTestCredentials(t)
			t.Setenv(tc.name, "  ")
			_, err := Load(writeConfig(t, baseTestConfig))
			want := tc.field + " (${" + tc.name + "}) is required"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("got %v, want %s", err, want)
			}
		})
	}
}

func TestLoadRejectsInvalidModuleSettings(t *testing.T) {
	setTestCredentials(t)
	for _, tc := range []struct{ old, new, want string }{
		{"dimensions: 1024", "dimensions: 3", "rag.embedding"},
		{"parse_timeout: 15s", "parse_timeout: 0s", "knowledge.parse_timeout"},
		{"concurrency: 3", "concurrency: 0", "images.concurrency"},
		{"fixture-bucket", " ", "r2.bucket"},
		{"endpoint: \"https://example.com\"", "endpoint: \"\"", "r2.account_id or r2.endpoint"},
		{"tavily:\n  timeout: 5s", "tavily:\n  timeout: 0s", "tavily.timeout"},
		{"app_id: fixture-app", "app_id: \"\"", "wechat.app_id"},
		{"tavily:", "tavily:\n  enabled: false", "enabled"},
		{"images:", "images:\n  enabled: false", "enabled"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			_, err := Load(writeConfig(t, strings.Replace(baseTestConfig, tc.old, tc.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
	t.Setenv("WOOD_TEST_DATABASE_DSN", "postgres://fixture:private-credential@localhost:bad/learn")
	if _, err := Load(writeConfig(t, baseTestConfig)); err == nil || !strings.Contains(err.Error(), "database.dsn") || strings.Contains(err.Error(), "private-credential") {
		t.Fatalf("unexpected error for invalid DSN: %v", err)
	}
}

func TestLoadListenAddressDefaultsToLoopback(t *testing.T) {
	setTestCredentials(t)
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
	setTestCredentials(t)
	for _, name := range []string{"WOOD_TEST_DATABASE_DSN", "WOOD_TEST_MODEL_KEY", "WOOD_TEST_DOTENV_ADDR", "WOOD_TEST_DOTENV_UNUSED"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	yaml := strings.Replace(baseTestConfig, "127.0.0.1:8080", "${WOOD_TEST_DOTENV_ADDR}", 1)
	path := writeConfig(t, yaml)
	dotenv := filepath.Join(filepath.Dir(path), ".env")
	if err := os.WriteFile(dotenv, []byte("WOOD_TEST_DATABASE_DSN='postgres://dev:p%23q$R@localhost/learn'\nWOOD_TEST_MODEL_KEY=local-model\nWOOD_TEST_DOTENV_ADDR=127.0.0.1:9090\nWOOD_TEST_DOTENV_UNUSED=ignored\n"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.DSN != "postgres://dev:p%23q$R@localhost/learn" || cfg.LLM.APIKey != "local-model" || cfg.HTTP.Address != "127.0.0.1:9090" {
		t.Fatal(".env values did not resolve through the YAML references")
	}
	if _, set := os.LookupEnv("WOOD_TEST_DOTENV_ADDR"); set {
		t.Fatal(".env values leaked into the process environment")
	}

	t.Setenv("WOOD_TEST_DOTENV_ADDR", "127.0.0.1:9191")
	t.Setenv("WOOD_TEST_MODEL_KEY", "override-model")
	cfg, err = Load(path)
	if err != nil || cfg.HTTP.Address != "127.0.0.1:9191" || cfg.LLM.APIKey != "override-model" {
		t.Fatalf("process environment did not override .env: %v", err)
	}
	t.Setenv("WOOD_TEST_MODEL_KEY", "")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "llm.api_key") {
		t.Fatalf("empty process environment did not override .env: %v", err)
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
	setTestCredentials(t)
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

func TestLoadRejectsInvalidYAMLAndSecretReferences(t *testing.T) {
	setTestCredentials(t)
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

const baseTestConfig = coreTestConfig + storageTestConfig + ragTestConfig + providerTestConfig

const coreTestConfig = `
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
`

const storageTestConfig = `
r2:
  bucket: fixture-bucket
  endpoint: "https://example.com"
  timeout: 5s
  access_key_id: "${WOOD_TEST_STORAGE_ID}"
  secret_access_key: "${WOOD_TEST_STORAGE_KEY}"
`

const ragTestConfig = `
rag:
  timeout: 2s
  embedding:
    base_url: "https://example.com/embeddings"
    model: fixture-embedding
    dimensions: 1024
    api_key: "${WOOD_TEST_EMBEDDING_KEY}"
`

const providerTestConfig = `
wechat:
  app_id: fixture-app
  app_secret: "${WOOD_TEST_WECHAT_SECRET}"
  code_to_session_url: "https://example.com/wechat"
  timeout: 5s
  session_ttl: 24h
tavily:
  timeout: 5s
  base_url: "https://example.com/tavily"
  api_key: "${WOOD_TEST_TAVILY_KEY}"
images:
  timeout: 5s
  endpoint: "https://example.com/images"
  model: fixture-image
  size: "1024*1024"
  concurrency: 3
  daily_limit: 20
  download_hosts: ["example.com"]
  api_key: "${WOOD_TEST_IMAGES_KEY}"
`

func setTestCredentials(t *testing.T) {
	t.Helper()
	t.Setenv("WOOD_TEST_DATABASE_DSN", "postgres://fixture@localhost/learn")
	t.Setenv("WOOD_TEST_MODEL_KEY", "fixture-model-key")
	t.Setenv("WOOD_TEST_WECHAT_SECRET", "fixture-wechat-secret")
	t.Setenv("WOOD_TEST_TAVILY_KEY", "fixture-tavily-key")
	t.Setenv("WOOD_TEST_EMBEDDING_KEY", "fixture-embedding-key")
	t.Setenv("WOOD_TEST_IMAGES_KEY", "fixture-images-key")
	t.Setenv("WOOD_TEST_STORAGE_ID", "fixture-storage-id")
	t.Setenv("WOOD_TEST_STORAGE_KEY", "fixture-storage-key")
}

func TestQuizConcurrency(t *testing.T) {
	setTestCredentials(t)
	cfg, err := Load(writeConfig(t, baseTestConfig))
	if err != nil || cfg.Quiz != (Quiz{TaskConcurrency: 3, ReportConcurrency: 3}) {
		t.Fatalf("defaults: %+v, %v", cfg.Quiz, err)
	}
	path := writeConfig(t, baseTestConfig+`
quiz:
  task_concurrency: "${WOOD_TEST_TASKS:-5}"
  report_concurrency: "${WOOD_TEST_REPORTS:-2}"
`)
	cfg, err = Load(path)
	if err != nil || cfg.Quiz != (Quiz{TaskConcurrency: 5, ReportConcurrency: 2}) {
		t.Fatalf("fallbacks: %+v, %v", cfg.Quiz, err)
	}
	t.Setenv("WOOD_TEST_TASKS", "2")
	t.Setenv("WOOD_TEST_REPORTS", "4")
	cfg, err = Load(path)
	if err != nil || cfg.Quiz != (Quiz{TaskConcurrency: 2, ReportConcurrency: 4}) {
		t.Fatalf("overrides: %+v, %v", cfg.Quiz, err)
	}
	for _, field := range []string{"task_concurrency", "report_concurrency"} {
		for _, value := range []string{"0", "-1", "invalid"} {
			if _, err := Load(writeConfig(t, baseTestConfig+"\nquiz:\n  "+field+": "+value+"\n")); err == nil {
				t.Errorf("accepted %s=%s", field, value)
			}
		}
	}
}
