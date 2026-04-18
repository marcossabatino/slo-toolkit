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

// PrometheusClient queries the Prometheus HTTP API.
type PrometheusClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewPrometheus creates a client for the given Prometheus base URL.
func NewPrometheus(baseURL string) *PrometheusClient {
	return &PrometheusClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type promResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Value []interface{} `json:"value"` // [timestamp, "value"]
		} `json:"result"`
	} `json:"data"`
	Error string `json:"error"`
}

// QueryInstant executes an instant query against /api/v1/query.
func (p *PrometheusClient) QueryInstant(ctx context.Context, query string) (float64, error) {
	endpoint := fmt.Sprintf("%s/api/v1/query", p.baseURL)
	params := url.Values{}
	params.Set("query", query)
	params.Set("time", strconv.FormatInt(time.Now().Unix(), 10))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read body: %w", err)
	}

	var pr promResponse
	if err := json.Unmarshal(body, &pr); err != nil {
		return 0, fmt.Errorf("parse response: %w", err)
	}
	if pr.Status != "success" {
		return 0, fmt.Errorf("prometheus error: %s", pr.Error)
	}
	if len(pr.Data.Result) == 0 {
		return 0, fmt.Errorf("empty result set for query: %s", query)
	}

	rawVal, ok := pr.Data.Result[0].Value[1].(string)
	if !ok {
		return 0, fmt.Errorf("unexpected value type in result")
	}
	return strconv.ParseFloat(rawVal, 64)
}

// QueryRange executes a range query and returns the sum of values across the window.
// It uses increase() semantics: the total increase over [start, end].
func (p *PrometheusClient) QueryRange(ctx context.Context, query string, start, end time.Time) (float64, error) {
	duration := end.Sub(start)
	wrappedQuery := fmt.Sprintf("sum(increase((%s)[%s:]))", query, formatPromDuration(duration))
	return p.QueryInstant(ctx, wrappedQuery)
}

func formatPromDuration(d time.Duration) string {
	h := int(d.Hours())
	if h > 0 && h%24 == 0 {
		return fmt.Sprintf("%dd", h/24)
	}
	return fmt.Sprintf("%dh", h)
}
