package connectors

import (
	"context"
	"fmt"
	"math"
)

type fxEndpoint struct {
	url    string
	source string
}

var defaultFXEndpoints = []fxEndpoint{
	{url: "https://api.frankfurter.dev/v1/latest?base=USD&symbols=CNY", source: "frankfurter.dev"},
	{url: "https://open.er-api.com/v6/latest/USD", source: "open.er-api.com"},
}

type fxRatesResponse struct {
	Rates map[string]float64 `json:"rates"`
}

// FetchUSDCNY fetches zero-auth USD->CNY exchange rate from Frankfurter (ECB) with open.er-api fallback.
func FetchUSDCNY(ctx context.Context, client *SafeClient) (float64, string, error) {
	return fetchUSDCNYFrom(ctx, client, defaultFXEndpoints)
}

func fetchUSDCNYFrom(ctx context.Context, client *SafeClient, endpoints []fxEndpoint) (float64, string, error) {
	var lastErr error
	for _, ep := range endpoints {
		var resp fxRatesResponse
		if err := client.GetJSON(ctx, ep.url, &resp); err != nil {
			lastErr = fmt.Errorf("%s: %w", ep.source, err)
			continue
		}
		rate := resp.Rates["CNY"]
		if !math.IsNaN(rate) && !math.IsInf(rate, 0) && rate >= 4.0 && rate <= 15.0 {
			return rate, ep.source, nil
		}
		lastErr = fmt.Errorf("%s: invalid CNY rate %.4f", ep.source, rate)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no FX endpoints configured")
	}
	return 0, "", lastErr
}
