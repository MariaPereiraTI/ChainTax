package prices

// SetBaseURLForTest points the client at a test server. Production code has
// no way to change the host, so a key can only be sent to CoinGecko.
func (s *Service) SetBaseURLForTest(baseURL string) { s.client.baseURL = baseURL }
