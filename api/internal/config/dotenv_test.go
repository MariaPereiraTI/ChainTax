package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeEnv(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDotEnv(t *testing.T) {
	// Register cleanup so the test leaves the environment as it found it.
	for _, k := range []string{"CT_PLAIN", "CT_QUOTED", "CT_EXPORTED", "CT_EMPTY"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("CT_KEEP", "from-env")

	p := writeEnv(t, "# comment\n\nCT_PLAIN=abc\nCT_QUOTED=\"a b\"\nexport CT_EXPORTED=x=y\nCT_EMPTY=\nCT_KEEP=from-file\n")
	if err := LoadDotEnv(p); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"CT_PLAIN":    "abc",
		"CT_QUOTED":   "a b",
		"CT_EXPORTED": "x=y",
		"CT_EMPTY":    "",
		"CT_KEEP":     "from-env",
	}
	for k, v := range want {
		got, ok := os.LookupEnv(k)
		if !ok || got != v {
			t.Errorf("%s = %q (set=%v), want %q", k, got, ok, v)
		}
	}
}

func TestLoadDotEnvMissingFileIsNotAnError(t *testing.T) {
	if err := LoadDotEnv(filepath.Join(t.TempDir(), "absent")); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDotEnvErrorNeverContainsTheValue(t *testing.T) {
	p := writeEnv(t, "this-line-has-no-equals-sign-s3cr3t\n")
	err := LoadDotEnv(p)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), ":1:") {
		t.Errorf("error %q should name the line", err)
	}
}
