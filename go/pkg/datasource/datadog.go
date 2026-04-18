package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DatadogClient queries the Datadog Metrics API v1.
type DatadogClient struct {
	apiKey     string
	appKey     string
	site       string // e.g. "datadoghq.com"
	httpClient *http.Client
}

// NewDatadog creates a Datadog metrics client.
func NewDatadog(apiKey, appKey, site string) *DatadogClient {
	if site == "" {
		site = "datadoghq.com"
	}
	return &DatadogClient{
		apiKey: apiKey,
		appKey: appKey,
		site:   site,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type ddQueryResponse struct {
	Series []struct {
		Pointlist [][]float64 `json:"pointlist"`
	} `json:"series"`
}

// QueryInstant queries the last data point for a Datadog metrics query.
func (d *DatadogClient) QueryInstant(ctx context.Context, query string) (float64, error) {
	now := time.Now()
	return d.queryScalar(ctx, query, now.Add(-5*time.Minute), now)
}

// QueryRange queries the aggregated value of a metric over [start, end].
func (d *DatadogClient) QueryRange(ctx context.Context, query string, start, end time.Time) (float64, error) {
	return d.queryScalar(ctx, query, start, end)
}

func (d *DatadogClient) queryScalar(ctx context.Context, query string, start, end time.Time) (float64, error) {
	endpoint := fmt.Sprintf("https://api.%s/api/v1/query", d.site)

	params := url.Values{}
	params.Set("query", query)
	params.Set("from", strconv.FormatInt(start.Unix(), 10))
	params.Set("to", strconv.FormatInt(end.Unix(), 10))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("DD-API-KEY", d.apiKey)
	req.Header.Set("DD-APPLICATION-KEY", d.appKey)
	req.Header.Set("Accept", "application/json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("datadog API %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read body: %w", err)
	}

	var result ddQueryResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return 0, fmt.Errorf("parse response: %w", err)
	}
	if len(result.Series) == 0 || len(result.Series[0].Pointlist) == 0 {
		return 0, fmt.Errorf("empty result for query: %s", query)
	}

	// Sum all data points — appropriate for counter-based SLIs.
	var sum float64
	for _, point := range result.Series[0].Pointlist {
		if len(point) >= 2 {
			sum += point[1]
		}
	}
	return sum, nil
}
