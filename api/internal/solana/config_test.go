package solana

import (
	"strings"
	"testing"
)

func TestConfigFromEnv(t *testing.T) {
	t.Setenv(EnvRPCURL, "")
	t.Setenv(EnvRPCURLAlias, "")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvRPCURL) {
		t.Fatalf("error = %v, want a mention of %s", err, EnvRPCURL)
	}

	t.Setenv(EnvRPCURL, "https://example.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL.Reveal() != "https://example.invalid/rpc" {
		t.Fatalf("RPCURL = %q", config.RPCURL.Reveal())
	}
}

func TestConfigFromEnvRPCURLAlias(t *testing.T) {
	t.Setenv(EnvRPCURL, "")
	t.Setenv(EnvRPCURLAlias, "https://alias.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL.Reveal() != "https://alias.invalid/rpc" {
		t.Fatalf("RPCURL = %q, want the alias value", config.RPCURL.Reveal())
	}

	t.Setenv(EnvRPCURL, "https://canonical.invalid/rpc")
	config, err = ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL.Reveal() != "https://canonical.invalid/rpc" {
		t.Fatalf("RPCURL = %q, want %s to win", config.RPCURL.Reveal(), EnvRPCURL)
	}
}
