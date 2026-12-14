package prices

import (
	"chaintax/api/internal/secret"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const (
	// coinGeckoURL is fixed so the API key can only ever reach CoinGecko.
	coinGeckoURL = "https://pro-api.coingecko.com/api/v3"
	apiKeyHeader = "x-cg-pro-api-key"
	// maxResponseBytes bounds one response; an hour of candles is far smaller.
	maxResponseBytes = 1 << 20
)

type client struct {
	baseURL string
	apiKey  secret.Secret
	http    *http.Client
}

func newClient(apiKey secret.Secret) *client {
	return &client{
		baseURL: coinGeckoURL,
		apiKey:  apiKey,
		http: &http.Client{
			// A redirect would carry the key to another address.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// statusError is a response other than 200.
type statusError struct{ code int }

func (e statusError) Error() string { return fmt.Sprintf("request price: http status %d", e.code) }

// get returns the exact body of a 200 response. Errors never carry the key,
// which travels only in a header.
func (c *client) get(ctx context.Context, endpoint string, params map[string]string) ([]byte, error) {
	query := url.Values{}
	for name, value := range params {
		query.Set(name, value)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	request.Header.Set(apiKeyHeader, c.apiKey.Reveal())
	request.Header.Set("Accept", "application/json")

	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request price: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return nil, statusError{code: response.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("read response: larger than %d bytes", maxResponseBytes)
	}
	return body, nil
}
