package observability

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// LogLine is one log entry for the console.
type LogLine struct {
	Timestamp string `json:"timestamp"`
	Line      string `json:"line"`
}

// LokiClient queries Loki query_range API.
type LokiClient struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewLokiClient(baseURL string) *LokiClient {
	return &LokiClient{
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// QueryRange fetches recent log lines for logql (last hour).
func (c *LokiClient) QueryRange(logql string, limit int) ([]LogLine, error) {
	end := time.Now()
	start := end.Add(-1 * time.Hour)
	return c.QueryRangeWindow(logql, limit, start, end)
}

// QueryRangeWindow fetches log lines for logql within [start, end].
func (c *LokiClient) QueryRangeWindow(logql string, limit int, start, end time.Time) ([]LogLine, error) {
	if limit <= 0 {
		limit = 100
	}
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() || !start.Before(end) {
		start = end.Add(-1 * time.Hour)
	}
	base := strings.TrimSuffix(c.BaseURL, "/")
	u, err := url.Parse(base + "/loki/api/v1/query_range")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("query", logql)
	q.Set("limit", strconv.Itoa(limit))
	q.Set("direction", "backward")
	q.Set("start", strconv.FormatInt(start.UnixNano(), 10))
	q.Set("end", strconv.FormatInt(end.UnixNano(), 10))
	u.RawQuery = q.Encode()

	res, err := c.HTTPClient.Get(u.String())
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("loki %s: %s", res.Status, string(body))
	}

	var parsed struct {
		Data struct {
			Result []struct {
				Values [][]string `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	var lines []LogLine
	for _, stream := range parsed.Data.Result {
		for _, pair := range stream.Values {
			if len(pair) < 2 {
				continue
			}
			ts := pair[0]
			if ns, err := strconv.ParseInt(ts, 10, 64); err == nil {
				ts = time.Unix(0, ns).Format(time.RFC3339Nano)
			}
			lines = append(lines, LogLine{Timestamp: ts, Line: pair[1]})
		}
	}
	return lines, nil
}
