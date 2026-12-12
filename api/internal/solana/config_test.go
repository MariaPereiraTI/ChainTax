package solana

import (
	"strings"
	"testing"
)

// clearNetworkEnv leaves every variable the configuration reads empty.
func clearNetworkEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		EnvRPCURL, EnvRPCURLAlias, EnvNetwork, EnvAllowMainnet,
		EnvDevnetRPCURL, EnvDevnetRPCURLAlias,
	} {
		t.Setenv(name, "")
	}
}

// allowMainnet is the explicit setup of a mainnet read: the network, its own
// endpoint and the second, deliberate confirmation.
func allowMainnet(t *testing.T, url string) {
	t.Helper()
	t.Setenv(EnvNetwork, NetworkMainnet)
	t.Setenv(EnvAllowMainnet, "true")
	t.Setenv(EnvRPCURL, url)
}

func TestTheNetworkDefaultsToDevnet(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.Network != NetworkDevnet || NetworkDevnet != "devnet" || DefaultNetwork != NetworkDevnet {
		t.Fatalf("network = %q, default = %q", config.Network, DefaultNetwork)
	}
}

func TestADefaultRunNeedsTheDevnetURL(t *testing.T) {
	clearNetworkEnv(t)
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvDevnetRPCURL) {
		t.Fatalf("error = %v, want a mention of %s", err, EnvDevnetRPCURL)
	}
}

func TestDevnetURLAliasAndPrecedence(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvDevnetRPCURLAlias, "https://dev-alias.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.RPCURL.Reveal() != "https://dev-alias.invalid/rpc" {
		t.Fatalf("RPCURL = %q, want the alias value", config.RPCURL.Reveal())
	}

	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	config, err = ConfigFromEnv()
	if err != nil || config.RPCURL.Reveal() != "https://dev.invalid/rpc" {
		t.Fatalf("%s must win: url = %q, err = %v", EnvDevnetRPCURL, config.RPCURL.Reveal(), err)
	}
}

func TestDevnetNeverUsesTheMainnetURL(t *testing.T) {
	clearNetworkEnv(t)
	// A mainnet URL left in the environment must never be used for devnet,
	// whether the network is named or is the default.
	t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
	t.Setenv(EnvRPCURLAlias, "https://main-alias.invalid/rpc")
	for _, network := range []string{"", NetworkDevnet} {
		t.Setenv(EnvNetwork, network)
		if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvDevnetRPCURL) {
			t.Fatalf("network %q: error = %v, want a mention of %s", network, err, EnvDevnetRPCURL)
		}
	}
}

func TestDevnetReportsTheMainnetVariablesItIgnored(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
	t.Setenv(EnvRPCURLAlias, "https://main-alias.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(config.Ignored, ","); got != EnvRPCURL+","+EnvRPCURLAlias {
		t.Fatalf("Ignored = %q", got)
	}
	// Only the names are reported, never a value.
	for _, name := range config.Ignored {
		if strings.Contains(name, "invalid") {
			t.Fatalf("Ignored holds a value: %q", name)
		}
	}
}

func TestMainnetNeedsTheSecondConfirmation(t *testing.T) {
	for _, allow := range []string{"", "false", "1", "yes", "TRUE", "true "} {
		clearNetworkEnv(t)
		t.Setenv(EnvNetwork, NetworkMainnet)
		t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
		t.Setenv(EnvAllowMainnet, allow)
		if allow == "true " {
			// Surrounding space is trimmed, like every other variable.
			if _, err := ConfigFromEnv(); err != nil {
				t.Fatalf("%q: %v", allow, err)
			}
			continue
		}
		if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvAllowMainnet) {
			t.Fatalf("%s=%q: error = %v, want a mention of %s", EnvAllowMainnet, allow, err, EnvAllowMainnet)
		}
	}
}

func TestMainnetReadsOnlyTheMainnetURL(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	t.Setenv(EnvNetwork, NetworkMainnet)
	t.Setenv(EnvAllowMainnet, "true")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvRPCURL) {
		t.Fatalf("error = %v, want the mainnet URL to be required", err)
	}

	allowMainnet(t, "https://main.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.Network != NetworkMainnet || NetworkMainnet != "mainnet-beta" || config.RPCURL.Reveal() != "https://main.invalid/rpc" {
		t.Fatalf("network = %q, url = %q", config.Network, config.RPCURL.Reveal())
	}
	if got := strings.Join(config.Ignored, ","); got != EnvDevnetRPCURL {
		t.Fatalf("Ignored = %q, want the devnet variable", got)
	}
}

func TestMainnetURLAliasAndPrecedence(t *testing.T) {
	clearNetworkEnv(t)
	t.Setenv(EnvNetwork, NetworkMainnet)
	t.Setenv(EnvAllowMainnet, "true")
	t.Setenv(EnvRPCURLAlias, "https://alias.invalid/rpc")
	config, err := ConfigFromEnv()
	if err != nil || config.RPCURL.Reveal() != "https://alias.invalid/rpc" {
		t.Fatalf("alias: url = %q, err = %v", config.RPCURL.Reveal(), err)
	}
	t.Setenv(EnvRPCURL, "https://canonical.invalid/rpc")
	config, err = ConfigFromEnv()
	if err != nil || config.RPCURL.Reveal() != "https://canonical.invalid/rpc" {
		t.Fatalf("%s must win: url = %q, err = %v", EnvRPCURL, config.RPCURL.Reveal(), err)
	}
}

func TestAnUnknownNetworkIsRefused(t *testing.T) {
	for _, value := range []string{"testnet", "Devnet", "mainnet", "devnet,mainnet-beta"} {
		clearNetworkEnv(t)
		t.Setenv(EnvNetwork, value)
		t.Setenv(EnvAllowMainnet, "true")
		t.Setenv(EnvRPCURL, "https://main.invalid/rpc")
		t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
		if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), EnvNetwork) {
			t.Fatalf("%q: error = %v, want a mention of %s", value, err, EnvNetwork)
		}
	}
	// Surrounding space is trimmed, like every other variable.
	clearNetworkEnv(t)
	t.Setenv(EnvNetwork, " devnet ")
	t.Setenv(EnvDevnetRPCURL, "https://dev.invalid/rpc")
	if _, err := ConfigFromEnv(); err != nil {
		t.Fatalf("padded name: %v", err)
	}
}

func TestParseNetwork(t *testing.T) {
	for _, name := range []string{NetworkMainnet, NetworkDevnet} {
		if got, err := ParseNetwork(name); err != nil || got != name {
			t.Fatalf("ParseNetwork(%q) = %q, %v", name, got, err)
		}
	}
	// There is no silent default: a caller that does not know its network is wrong.
	for _, name := range []string{"", "testnet", "Devnet", "mainnet"} {
		if _, err := ParseNetwork(name); err == nil {
			t.Fatalf("ParseNetwork(%q) accepted", name)
		}
	}
}

func TestOnlyMainnetHasAMarket(t *testing.T) {
	if !HasMarket(NetworkMainnet) || HasMarket(NetworkDevnet) || HasMarket("") {
		t.Fatalf("HasMarket: mainnet %v, devnet %v, empty %v", HasMarket(NetworkMainnet), HasMarket(NetworkDevnet), HasMarket(""))
	}
}
