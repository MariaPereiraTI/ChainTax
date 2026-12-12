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
)

const (
	// EnvRPCURL is the required Solana JSON-RPC endpoint variable.
	EnvRPCURL = "CHAINTAX_SOLANA_RPC_URL"
	// EnvRPCURLAlias is the shorter name used by the README and .env.example.
	// It is read only when EnvRPCURL is empty.
	EnvRPCURLAlias = "SOLANA_RPC_URL"

	// EnvNetwork picks the network: mainnet-beta (the default) or devnet.
	EnvNetwork = "CHAINTAX_SOLANA_NETWORK"
	// EnvDevnetRPCURL and its alias are the endpoint of devnet. Devnet never
	// falls back to the mainnet variables, so a mainnet key left in the
	// environment is not used, and not answered for, as devnet.
	EnvDevnetRPCURL      = "CHAINTAX_SOLANA_DEVNET_RPC_URL"
	EnvDevnetRPCURLAlias = "SOLANA_DEVNET_RPC_URL"
)

// Config is the runtime configuration loaded from the environment.
type Config struct {
	RPCURL  secret.Secret
	Network string
}

// ConfigFromEnv reads the Solana variables. The URL value is never logged.
// The network defaults to mainnet-beta; devnet is chosen explicitly and reads
// its own endpoint.
func ConfigFromEnv() (Config, error) {
	network := strings.TrimSpace(os.Getenv(EnvNetwork))
	switch network {
	case "":
		network = NetworkMainnet
	case NetworkMainnet, NetworkDevnet:
	default:
		return Config{}, fmt.Errorf("%s must be %s or %s", EnvNetwork, NetworkMainnet, NetworkDevnet)
	}

	primary, alias := EnvRPCURL, EnvRPCURLAlias
	if network == NetworkDevnet {
		primary, alias = EnvDevnetRPCURL, EnvDevnetRPCURLAlias
	}
	rpcURL := strings.TrimSpace(os.Getenv(primary))
	if rpcURL == "" {
		rpcURL = strings.TrimSpace(os.Getenv(alias))
	}
	if rpcURL == "" {
		return Config{}, fmt.Errorf("%s or %s is required", primary, alias)
	}
	return Config{RPCURL: secret.New(rpcURL), Network: network}, nil
}
