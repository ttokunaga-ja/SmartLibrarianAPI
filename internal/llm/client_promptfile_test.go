package llm

import (
	"os"
	"testing"
)

func TestLoadSystemPromptFromFile(t *testing.T) {
	tmp, err := os.CreateTemp("", "desc_prompt_*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())
	content := "TEST PROMPT CONTENT"
	if err := os.WriteFile(tmp.Name(), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Setenv("GEMINI_DESC_SYSTEM_PROMPT_FILE", tmp.Name()); err != nil {
		t.Fatal(err)
	}
	defer os.Unsetenv("GEMINI_DESC_SYSTEM_PROMPT_FILE")
	defer os.Unsetenv("GEMINI_DESC_SYSTEM_PROMPT")
	defer os.Unsetenv("APP_ENV")

	s, err := loadSystemPrompt("GEMINI_DESC_SYSTEM_PROMPT", "GEMINI_DESC_SYSTEM_PROMPT_FILE")
	if err != nil {
		t.Fatalf("expected no error: %v", err)
	}
	if s != content {
		t.Fatalf("unexpected content: %q", s)
	}
}

func TestLoadSystemPromptFallbackToEnv(t *testing.T) {
	_ = os.Setenv("GEMINI_DESC_SYSTEM_PROMPT_FILE", "nonexistent-file-123")
	_ = os.Setenv("GEMINI_DESC_SYSTEM_PROMPT", "env content")
	_ = os.Setenv("APP_ENV", "development")
	defer os.Unsetenv("GEMINI_DESC_SYSTEM_PROMPT_FILE")
	defer os.Unsetenv("GEMINI_DESC_SYSTEM_PROMPT")
	defer os.Unsetenv("APP_ENV")

	s, err := loadSystemPrompt("GEMINI_DESC_SYSTEM_PROMPT", "GEMINI_DESC_SYSTEM_PROMPT_FILE")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if s != "env content" {
		t.Fatalf("expected fallback to env content, got %q", s)
	}
}

func TestLoadSystemPromptFailInProduction(t *testing.T) {
	_ = os.Setenv("GEMINI_DESC_SYSTEM_PROMPT_FILE", "nonexistent-file-123")
	_ = os.Unsetenv("GEMINI_DESC_SYSTEM_PROMPT")
	_ = os.Setenv("APP_ENV", "production")
	defer os.Unsetenv("GEMINI_DESC_SYSTEM_PROMPT_FILE")
	defer os.Unsetenv("APP_ENV")

	_, err := loadSystemPrompt("GEMINI_DESC_SYSTEM_PROMPT", "GEMINI_DESC_SYSTEM_PROMPT_FILE")
	if err == nil {
		t.Fatalf("expected an error in production when prompt file cannot be read")
	}
}
