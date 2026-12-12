// Command chaintax-api serves the ChainTax engine over HTTP.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"chaintax/api/internal/config"
	"chaintax/api/internal/events"
	"chaintax/api/internal/httpapi"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

const (
	defaultPort        = "8080"
	defaultRawStoreDir = "data/raw"
	shutdownTimeout    = 10 * time.Second
	// networkCheckTimeout bounds the genesis check at startup.
	networkCheckTimeout = 15 * time.Second
)

func main() {
	// The API runs from api/ (npm run api) or from the repository root.
	for _, path := range []string{".env", "../.env"} {
		if err := config.LoadDotEnv(path); err != nil {
			log.Fatalf("loading %s: %v", path, err)
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("chaintax-api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	solanaConfig, err := solana.ConfigFromEnv()
	if err != nil {
		return err
	}

	client, err := solana.NewRPCClient(solana.RPCClientConfig{URL: solanaConfig.RPCURL})
	if err != nil {
		return err
	}
	// Measure the network instead of trusting the variable that names it: a
	// mainnet endpoint set as devnet would label real data as devnet.
	checkCtx, cancelCheck := context.WithTimeout(context.Background(), networkCheckTimeout)
	err = client.CheckNetwork(checkCtx, solanaConfig.Network)
	cancelCheck()
	if err != nil {
		return fmt.Errorf("the RPC endpoint is not %s: %w", solanaConfig.Network, err)
	}
	if solana.HasMarket(solanaConfig.Network) {
		logger.Warn("reading "+solanaConfig.Network+": real data, not the development network", "network", solanaConfig.Network)
	} else {
		logger.Warn("reading "+solanaConfig.Network+": nothing here is traded, so prices are the mainnet prices of the same asset", "network", solanaConfig.Network)
	}
	if len(solanaConfig.Ignored) > 0 {
		// Names only: the values may hold a key.
		logger.Warn("variables of the other network are set and not used", "network", solanaConfig.Network, "variables", solanaConfig.Ignored)
	}
	store, err := solana.NewFileStore(envOrDefault("CHAINTAX_RAW_STORE_DIR", defaultRawStoreDir))
	if err != nil {
		return err
	}
	reader, err := solana.NewReader(solana.ReaderConfig{Client: client, Store: store})
	if err != nil {
		return err
	}

	coinGeckoKey := prices.KeyFromEnv()
	if coinGeckoKey.IsZero() {
		logger.Warn(prices.EnvAPIKey + " is not set: every supported asset will have no price")
	}
	priceService, err := prices.New(prices.Config{
		APIKey:     coinGeckoKey,
		Store:      store,
		Logger:     logger,
		PoolPrices: poolPricesFromEnv(logger),
		Network:    solanaConfig.Network,
	})
	if err != nil {
		return err
	}

	engine := events.NewEngine()
	api, err := httpapi.New(httpapi.Config{
		Reader:             reader,
		Engine:             engine,
		Prices:             priceService,
		Raw:                store,
		Network:            solanaConfig.Network,
		Logger:             logger,
		RateLimitPerMinute: rateLimitFromEnv(logger),
		TrustedProxyHeader: strings.TrimSpace(os.Getenv("CHAINTAX_TRUSTED_PROXY_HEADER")),
	})
	if err != nil {
		return err
	}

	address := listenAddress()
	server := &http.Server{
		Addr:              address,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Open the port before saying so: a host reads the log to learn the service is up.
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()
	logger.Info("chaintax-api listening", "address", address)

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return nil
}

// listenAddress prefers PORT, which cloud hosts set, then the repository's
// CHAINTAX_API_ADDR, then the default.
func listenAddress() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		if strings.Contains(port, ":") {
			return port
		}
		return ":" + port
	}
	if address := strings.TrimSpace(os.Getenv("CHAINTAX_API_ADDR")); address != "" {
		return address
	}
	return ":" + defaultPort
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// poolPricesFromEnv reads CHAINTAX_POOL_PRICES. Pool prices stay off unless it
// is a true value: they widen what the API prices beyond what v1 promised.
func poolPricesFromEnv(logger *slog.Logger) bool {
	raw := strings.TrimSpace(os.Getenv("CHAINTAX_POOL_PRICES"))
	if raw == "" {
		return false
	}
	enabled, err := strconv.ParseBool(raw)
	if err != nil {
		logger.Warn("invalid CHAINTAX_POOL_PRICES, pool prices stay off")
		return false
	}
	if enabled {
		logger.Info("pool prices are on: tokens CoinGecko does not list are priced from liquid pools")
	}
	return enabled
}

func rateLimitFromEnv(logger *slog.Logger) int {
	raw := strings.TrimSpace(os.Getenv("CHAINTAX_RATE_LIMIT_PER_MINUTE"))
	if raw == "" {
		return httpapi.DefaultRateLimitPerMinute
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		logger.Warn("invalid CHAINTAX_RATE_LIMIT_PER_MINUTE, using default",
			"default", httpapi.DefaultRateLimitPerMinute)
		return httpapi.DefaultRateLimitPerMinute
	}
	return value
}
