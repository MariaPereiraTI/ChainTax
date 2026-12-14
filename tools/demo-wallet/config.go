package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	solana "github.com/solana-foundation/solana-go/v2"
)

// The tool reads only the Devnet endpoint. A mainnet variable left in the
// environment is never read, so it can never be used by mistake.
const (
	envRPC      = "CHAINTAX_SOLANA_DEVNET_RPC_URL"
	envRPCAlias = "SOLANA_DEVNET_RPC_URL"
	// envKeypair names the default keypair file. The file, not its content, is
	// what the variable holds.
	envKeypair = "DEMO_WALLET_KEYPAIR"
)

// loadDotEnv fills the Devnet endpoint variables from a .env file when the
// shell has not set them. Nothing else is read from the file.
func loadDotEnv(path string, getenv func(string) string, setenv func(string, string)) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		name, value, found := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !found || (name != envRPC && name != envRPCAlias && name != envKeypair) {
			continue
		}
		if getenv(name) == "" {
			setenv(name, strings.Trim(strings.TrimSpace(value), `"'`))
		}
	}
}

// rpcURL returns the Devnet endpoint from the environment.
func rpcURL(getenv func(string) string) (string, error) {
	for _, name := range []string{envRPC, envRPCAlias} {
		if value := strings.TrimSpace(getenv(name)); value != "" {
			return value, nil
		}
	}
	return "", fmt.Errorf("set %s (or %s) to a Devnet RPC URL", envRPC, envRPCAlias)
}

// demoWallet is the address registered in docs/demo-wallet.json, found from
// the working directory upwards. It is a public address.
type demoWallet struct {
	Network string `json:"network"`
	Address string `json:"address"`
}

func readDemoWallet(startDir string) (string, error) {
	dir := startDir
	for {
		candidate := filepath.Join(dir, "docs", "demo-wallet.json")
		data, err := os.ReadFile(candidate)
		if err == nil {
			var wallet demoWallet
			if err := json.Unmarshal(data, &wallet); err != nil {
				return "", errors.New("docs/demo-wallet.json is not valid JSON")
			}
			if wallet.Network != "devnet" {
				return "", fmt.Errorf("docs/demo-wallet.json is for %q, not devnet", wallet.Network)
			}
			if _, err := solana.PublicKeyFromBase58(wallet.Address); err != nil {
				return "", errors.New("docs/demo-wallet.json holds an invalid address")
			}
			return wallet.Address, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("docs/demo-wallet.json not found: pass the address with the flag")
		}
		dir = parent
	}
}

// errKeypair is returned for any keypair file that is refused. It never
// carries the content of the file.
var errKeypair = errors.New("keypair refused")

// loadKeypair reads a keypair in the solana-keygen format (a JSON array of 64
// bytes). It refuses a file that group or others can read, and a file inside a
// git working tree: a key there ends up in a commit sooner or later.
func loadKeypair(path string) (solana.PrivateKey, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: no keypair file given (use -keypair or %s)", errKeypair, envKeypair)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errKeypair, err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot read the file", errKeypair)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", errKeypair)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%w: the file is readable by others (%v); run chmod 600", errKeypair, info.Mode().Perm())
	}
	if insideGitTree(filepath.Dir(absolute)) {
		return nil, fmt.Errorf("%w: the file is inside a git working tree; keep keys outside any repository", errKeypair)
	}
	key, err := solana.PrivateKeyFromSolanaKeygenFile(absolute)
	if err != nil {
		return nil, fmt.Errorf("%w: not a solana-keygen file", errKeypair)
	}
	return key, nil
}

func insideGitTree(dir string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}
