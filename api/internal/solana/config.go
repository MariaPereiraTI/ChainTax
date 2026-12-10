package solana

import (
	"errors"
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
	// EnvDemoDevnet selects demo/devnet behaviour when true.
	EnvDemoDevnet = "CHAINTAX_DEMO_DEVNET"
)

// Config is the runtime configuration loaded from the environment.
type Config struct {
	RPCURL     string
	DemoDevnet bool
}

// ConfigFromEnv reads the Solana variables. The URL value is never logged.
func ConfigFromEnv() (Config, error) {
	rpcURL := strings.TrimSpace(os.Getenv(EnvRPCURL))
	if rpcURL == "" {
		rpcURL = strings.TrimSpace(os.Getenv(EnvRPCURLAlias))
	}
	if rpcURL == "" {
		return Config{}, fmt.Errorf("%s or %s is required", EnvRPCURL, EnvRPCURLAlias)
	}
	demoDevnet, err := parseBool(strings.TrimSpace(os.Getenv(EnvDemoDevnet)))
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", EnvDemoDevnet, err)
	}
	return Config{RPCURL: rpcURL, DemoDevnet: demoDevnet}, nil
}

func parseBool(value string) (bool, error) {
	switch strings.ToLower(value) {
	case "", "0", "false", "no", "off":
		return false, nil
	case "1", "true", "yes", "on":
		return true, nil
	default:
		return false, errors.New("must be a boolean")
	}
}
