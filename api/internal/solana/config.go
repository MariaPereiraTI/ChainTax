package solana

import (
	"chaintax/api/internal/secret"
	"fmt"
	"os"
	"strings"
)

// Networks the API can read. A page says which one it is from.
const (
	NetworkMainnet = "mainnet-beta"
	NetworkDevnet  = "devnet"

	// DefaultNetwork is what the API reads when nothing names a network. The
	// project works on devnet; mainnet is only ever read on purpose.
	DefaultNetwork = NetworkDevnet
)

// ParseNetwork returns a network name the API reads and refuses any other,
// the empty string included: a caller that does not know its network must say
// so instead of being given one. Only ConfigFromEnv applies DefaultNetwork.
func ParseNetwork(name string) (string, error) {
	switch name {
	case NetworkMainnet, NetworkDevnet:
		return name, nil
	}
	return "", fmt.Errorf("unknown network %q: want %s or %s", name, NetworkMainnet, NetworkDevnet)
}

// HasMarket reports whether the network has a market of its own. Only mainnet
// does: devnet is priced with the mainnet prices of the same asset.
func HasMarket(network string) bool { return network == NetworkMainnet }

const (
	// EnvRPCURL is the Solana JSON-RPC endpoint of mainnet-beta. It is read
	// only when mainnet is chosen.
	EnvRPCURL = "CHAINTAX_SOLANA_RPC_URL"
	// EnvRPCURLAlias is the shorter name used by the README and .env.example.
	// It is read only when EnvRPCURL is empty.
	EnvRPCURLAlias = "SOLANA_RPC_URL"

	// EnvNetwork picks the network: devnet (the default) or mainnet-beta.
	EnvNetwork = "CHAINTAX_SOLANA_NETWORK"
	// EnvAllowMainnet is the second, deliberate step of reading mainnet-beta.
	// Naming the network is not enough: a copied or left-over variable must not
	// point a development run at real data.
	EnvAllowMainnet = "CHAINTAX_ALLOW_MAINNET"

	// EnvDevnetRPCURL and its alias are the endpoint of devnet. Devnet never
	// falls back to the mainnet variables, so a mainnet key left in the
	// environment is not used, and not answered for, as devnet. The reverse
	// holds too.
	EnvDevnetRPCURL      = "CHAINTAX_SOLANA_DEVNET_RPC_URL"
	EnvDevnetRPCURLAlias = "SOLANA_DEVNET_RPC_URL"
)

// Config is the runtime configuration loaded from the environment.
type Config struct {
	RPCURL  secret.Secret
	Network string
	// Ignored names the endpoint variables of the other network that are set
	// and were not used. Only names: a value may hold a key.
	Ignored []string
}

// ConfigFromEnv reads the Solana variables. The URL value is never logged.
// The network is DefaultNetwork (devnet) unless the environment names another.
// Mainnet-beta needs its own endpoint and EnvAllowMainnet=true: the whole
// switch is configuration, and both steps are explicit.
func ConfigFromEnv() (Config, error) {
	network := strings.TrimSpace(os.Getenv(EnvNetwork))
	if network == "" {
		network = DefaultNetwork
	}
	if _, err := ParseNetwork(network); err != nil {
		return Config{}, fmt.Errorf("%s: %w", EnvNetwork, err)
	}

	primary, alias := EnvDevnetRPCURL, EnvDevnetRPCURLAlias
	otherPrimary, otherAlias := EnvRPCURL, EnvRPCURLAlias
	if network == NetworkMainnet {
		if strings.TrimSpace(os.Getenv(EnvAllowMainnet)) != "true" {
			return Config{}, fmt.Errorf("reading %s needs %s=true: the project runs on %s unless this is deliberate",
				NetworkMainnet, EnvAllowMainnet, NetworkDevnet)
		}
		primary, alias = EnvRPCURL, EnvRPCURLAlias
		otherPrimary, otherAlias = EnvDevnetRPCURL, EnvDevnetRPCURLAlias
	}
	rpcURL := strings.TrimSpace(os.Getenv(primary))
	if rpcURL == "" {
		rpcURL = strings.TrimSpace(os.Getenv(alias))
	}
	if rpcURL == "" {
		return Config{}, fmt.Errorf("%s or %s is required to read %s", primary, alias, network)
	}
	var ignored []string
	for _, name := range []string{otherPrimary, otherAlias} {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			ignored = append(ignored, name)
		}
	}
	return Config{RPCURL: secret.New(rpcURL), Network: network, Ignored: ignored}, nil
}
