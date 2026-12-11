package solana

import (
	"chaintax/api/internal/secret"
	"fmt"
	"os"
	"strings"
)

const (
	// EnvRPCURL is the required Solana JSON-RPC endpoint variable.
	EnvRPCURL = "CHAINTAX_SOLANA_RPC_URL"
	// EnvRPCURLAlias is the shorter name used by the README and .env.example.
	// It is read only when EnvRPCURL is empty.
	EnvRPCURLAlias = "SOLANA_RPC_URL"
)

// Config is the runtime configuration loaded from the environment.
type Config struct {
	RPCURL secret.Secret
}

// ConfigFromEnv reads the Solana variables. The URL value is never logged.
// The API reads mainnet-beta only: there is no devnet mode.
func ConfigFromEnv() (Config, error) {
	rpcURL := strings.TrimSpace(os.Getenv(EnvRPCURL))
	if rpcURL == "" {
		rpcURL = strings.TrimSpace(os.Getenv(EnvRPCURLAlias))
	}
	if rpcURL == "" {
		return Config{}, fmt.Errorf("%s or %s is required", EnvRPCURL, EnvRPCURLAlias)
	}
	return Config{RPCURL: secret.New(rpcURL)}, nil
}
