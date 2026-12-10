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
	t.Setenv(EnvDemoDevnet, "")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL != "https://example.invalid/rpc" {
		t.Fatalf("RPCURL = %q", config.RPCURL)
	}
	if config.DemoDevnet {
		t.Fatal("DemoDevnet should default to false")
	}
}

func TestConfigFromEnvRPCURLAlias(t *testing.T) {
	t.Setenv(EnvRPCURL, "")
	t.Setenv(EnvRPCURLAlias, "https://alias.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL != "https://alias.invalid/rpc" {
		t.Fatalf("RPCURL = %q, want the alias value", config.RPCURL)
	}

	t.Setenv(EnvRPCURL, "https://canonical.invalid/rpc")
	config, err = ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL != "https://canonical.invalid/rpc" {
		t.Fatalf("RPCURL = %q, want %s to win", config.RPCURL, EnvRPCURL)
	}
}

func TestConfigFromEnvBool(t *testing.T) {
	t.Setenv(EnvRPCURL, "https://example.invalid/rpc")
	for _, value := range []string{"1", "true", "TRUE", "yes", "on"} {
		t.Setenv(EnvDemoDevnet, value)
		config, err := ConfigFromEnv()
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if !config.DemoDevnet {
			t.Fatalf("%q: DemoDevnet = false, want true", value)
		}
	}
	for _, value := range []string{"0", "false", "no", "off"} {
		t.Setenv(EnvDemoDevnet, value)
		config, err := ConfigFromEnv()
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if config.DemoDevnet {
			t.Fatalf("%q: DemoDevnet = true, want false", value)
		}
	}

	t.Setenv(EnvDemoDevnet, "maybe")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvDemoDevnet) {
		t.Fatalf("error = %v, want a mention of %s", err, EnvDemoDevnet)
	}
}
