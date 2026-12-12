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

// clearNetworkEnv leaves every variable the configuration reads empty.
func clearNetworkEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{EnvRPCURL, EnvRPCURLAlias, EnvNetwork, EnvDevnetRPCURL, EnvDevnetRPCURLAlias} {
		t.Setenv(name, "")
	}
}

func TestTheNetworkDefaultsToMainnet(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.Network != NetworkMainnet || NetworkMainnet != "mainnet-beta" {
		t.Fatalf("network = %q", config.Network)
	}
}

func TestDevnetReadsOnlyTheDevnetURL(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvNetwork, "devnet")
	// A mainnet URL left in the environment must never be used for devnet.
	t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
	t.Setenv(EnvRPCURLAlias, "https://main-alias.invalid/rpc")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvDevnetRPCURL) {
		t.Fatalf("error = %v, want a mention of %s", err, EnvDevnetRPCURL)
	}

	t.Setenv(EnvDevnetRPCURLAlias, "https://dev-alias.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.Network != NetworkDevnet || NetworkDevnet != "devnet" || config.RPCURL.Reveal() != "https://dev-alias.invalid/rpc" {
		t.Fatalf("network = %q, url = %q", config.Network, config.RPCURL.Reveal())
	}

	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	config, err = ConfigFromEnv()
	if err != nil || config.RPCURL.Reveal() != "https://dev.invalid/rpc" {
		t.Fatalf("%s must win: url = %q, err = %v", EnvDevnetRPCURL, config.RPCURL.Reveal(), err)
	}
}

func TestMainnetIgnoresTheDevnetURL(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvRPCURL) {
		t.Fatalf("error = %v, want the mainnet URL to be required", err)
	}
}

func TestAnUnknownNetworkIsRefused(t *testing.T) {
	for _, value := range []string{"testnet", "Devnet", "mainnet", "mainnet-beta ", "devnet,mainnet-beta"} {
		clearNetworkEnv(t)
		t.Setenv(EnvNetwork, value)
		t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
		t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
		if value == "mainnet-beta " {
			// Surrounding space is trimmed, like every other variable.
			if _, err := ConfigFromEnv(); err != nil {
				t.Fatalf("%q: %v", value, err)
			}
			continue
		}
		if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvNetwork) {
			t.Fatalf("%q: error = %v, want a mention of %s", value, err, EnvNetwork)
		}
	}
}
