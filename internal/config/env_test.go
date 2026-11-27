package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFileLoadsValuesWithoutOverwritingProcessEnvironment(t *testing.T) {
	const fileOnlyKey = "SBMA_DOTENV_FILE_ONLY"
	const existingKey = "SBMA_DOTENV_EXISTING"
	t.Setenv(existingKey, "process")

	path := filepath.Join(t.TempDir(), ".env")
	content := fileOnlyKey + "=from-file\n" + existingKey + "=from-file\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	if err := loadEnvFile(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(fileOnlyKey); got != "from-file" {
		t.Fatalf("file-only environment value = %q, want %q", got, "from-file")
	}
	if got := os.Getenv(existingKey); got != "process" {
		t.Fatalf("existing environment value = %q, want %q", got, "process")
	}
}

func TestLoadEnvFileAllowsMissingFile(t *testing.T) {
	if err := loadEnvFile(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Fatalf("missing .env file should be optional: %v", err)
	}
}
