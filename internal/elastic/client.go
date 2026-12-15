package elastic

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gleet/internal/config"
)

const defaultRequestTimeout = 15 * time.Second

// APIError represents a non-2xx HTTP response returned by Elasticsearch.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("elasticsearch API error (status %d): %s", e.StatusCode, e.Body)
}

// ClusterInfo holds basic cluster metadata returned by GET /.
type ClusterInfo struct {
	ClusterName string `json:"cluster_name"`
	Version     struct {
		Number string `json:"number"`
	} `json:"version"`
}

type searchResponse struct {
	ScrollID string `json:"_scroll_id"`
	Hits     struct {
		Hits []struct {
			ID     string          `json:"_id"`
			Source json.RawMessage `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

// SearchDocument represents a single hit returned from an Elasticsearch _search query.
type SearchDocument struct {
	ID     string
	Source json.RawMessage
}

// Client communicates directly with an Elasticsearch cluster over HTTP/HTTPS.
type Client struct {
	httpClient *http.Client
	baseURL    string
	adapter    VersionAdapter
	auth       config.AuthConfig
	secret     string
}

// NewClient builds an Elasticsearch HTTP client from a validated connection profile
// and its resolved secret (token, API key, or Basic password).
func NewClient(profile config.Profile, secret string) (*Client, error) {
	profile.ApplyDefaults()
	if err := profile.Validate(); err != nil {
		return nil, fmt.Errorf("invalid profile: %w", err)
	}

	tlsCfg, err := buildTLSConfig(profile.TLS)
	if err != nil {
		return nil, fmt.Errorf("configure TLS: %w", err)
	}

	transport := &http.Transport{
		TLSClientConfig: tlsCfg,
	}

	return &Client{
		httpClient: &http.Client{
			Timeout:   defaultRequestTimeout,
			Transport: transport,
		},
		baseURL: strings.TrimRight(strings.TrimSpace(profile.Host), "/"),
		adapter: newVersionAdapter(profile.ESVersion),
		auth:    profile.Auth,
		secret:  secret,
	}, nil
}

// Adapter returns the Elasticsearch version adapter used by this client.
func (c *Client) Adapter() VersionAdapter {
	return c.adapter
}

// Ping queries GET / to verify connectivity, TLS, and authentication.
func (c *Client) Ping(ctx context.Context) (ClusterInfo, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return ClusterInfo{}, err
	}

	body, err := c.do(req)
	if err != nil {
		return ClusterInfo{}, err
	}

	var info ClusterInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return ClusterInfo{}, fmt.Errorf("decode cluster info: %w", err)
	}
	return info, nil
}

// Search executes POST /<index>/_search and returns the matched documents.
// If query is nil, a default match_all query with size 1000 is sent.
func (c *Client) Search(ctx context.Context, index string, query any) ([]SearchDocument, error) {
	docs, _, err := c.searchPage(ctx, index, query, "")
	return docs, err
}

// SearchAll retrieves all matching documents from index using the Elasticsearch Scroll API.
// If batchSize <= 0, it defaults to 1000 documents per page.
func (c *Client) SearchAll(ctx context.Context, index string, query any, batchSize int) ([]SearchDocument, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}
	if query == nil {
		query = map[string]any{
			"size": batchSize,
			"query": map[string]any{
				"match_all": map[string]any{},
			},
		}
	}

	docs, scrollID, err := c.searchPage(ctx, index, query, "1m")
	if err != nil {
		return nil, err
	}
	if scrollID != "" {
		defer c.clearScroll(scrollID)
	}

	all := make([]SearchDocument, 0, len(docs))
	all = append(all, docs...)

	// Stop early if the first page already returned fewer hits than batchSize.
	if len(docs) < batchSize || scrollID == "" {
		return all, nil
	}

	for {
		nextDocs, nextScrollID, err := c.scrollNext(ctx, scrollID, "1m")
		if err != nil {
			return nil, err
		}
		if nextScrollID != "" {
			scrollID = nextScrollID
		}
		if len(nextDocs) == 0 {
			break
		}
		all = append(all, nextDocs...)
		if len(nextDocs) < batchSize {
			break
		}
	}
	return all, nil
}

func (c *Client) searchPage(ctx context.Context, index string, query any, scroll string) ([]SearchDocument, string, error) {
	if strings.TrimSpace(index) == "" {
		return nil, "", errors.New("index name is required")
	}

	if query == nil {
		query = map[string]any{
			"size": 1000,
			"query": map[string]any{
				"match_all": map[string]any{},
			},
		}
	}

	payload, err := json.Marshal(query)
	if err != nil {
		return nil, "", fmt.Errorf("encode search query: %w", err)
	}

	path := fmt.Sprintf("/%s/_search", strings.TrimPrefix(index, "/"))
	if scroll != "" {
		path += "?scroll=" + scroll
	}
	req, err := c.newRequest(ctx, http.MethodPost, path, bytes.NewReader(payload))
	if err != nil {
		return nil, "", err
	}

	return c.decodeSearchResponse(req)
}

func (c *Client) scrollNext(ctx context.Context, scrollID, scroll string) ([]SearchDocument, string, error) {
	payload, err := json.Marshal(map[string]string{
		"scroll":    scroll,
		"scroll_id": scrollID,
	})
	if err != nil {
		return nil, "", fmt.Errorf("encode scroll request: %w", err)
	}

	req, err := c.newRequest(ctx, http.MethodPost, "/_search/scroll", bytes.NewReader(payload))
	if err != nil {
		return nil, "", err
	}
	return c.decodeSearchResponse(req)
}

func (c *Client) clearScroll(scrollID string) {
	payload, err := json.Marshal(map[string][]string{
		"scroll_id": {scrollID},
	})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := c.newRequest(ctx, http.MethodDelete, "/_search/scroll", bytes.NewReader(payload))
	if err != nil {
		return
	}
	_, _ = c.do(req)
}

func (c *Client) decodeSearchResponse(req *http.Request) ([]SearchDocument, string, error) {
	body, err := c.do(req)
	if err != nil {
		return nil, "", err
	}

	var resp searchResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, "", fmt.Errorf("decode search response: %w", err)
	}

	docs := make([]SearchDocument, 0, len(resp.Hits.Hits))
	for _, hit := range resp.Hits.Hits {
		docs = append(docs, SearchDocument{
			ID:     hit.ID,
			Source: hit.Source,
		})
	}
	return docs, resp.ScrollID, nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	switch c.auth.Type {
	case config.AuthNone, "":
	case config.AuthBearer:
		req.Header.Set("Authorization", "Bearer "+c.secret)
	case config.AuthAPIKey:
		req.Header.Set("Authorization", "ApiKey "+c.secret)
	case config.AuthBasic:
		req.SetBasicAuth(c.auth.Username, c.secret)
	default:
		return nil, fmt.Errorf("unsupported auth type %q", c.auth.Type)
	}

	return req, nil
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode >= http.StatusBadRequest {
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(body)),
		}
	}

	return body, nil
}

func buildTLSConfig(cfg config.TLSConfig) (*tls.Config, error) {
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	switch cfg.Mode {
	case config.TLSModeSystem, "":
		return tlsCfg, nil
	case config.TLSModeInsecure:
		tlsCfg.InsecureSkipVerify = true
		return tlsCfg, nil
	case config.TLSModeCustomCA:
		pool, err := loadCAPool(cfg.CAPath)
		if err != nil {
			return nil, err
		}
		tlsCfg.RootCAs = pool
		return tlsCfg, nil
	case config.TLSModeMTLS:
		cert, err := tls.LoadX509KeyPair(cfg.CertPath, cfg.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("load client keypair: %w", err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
		if strings.TrimSpace(cfg.CAPath) != "" {
			pool, err := loadCAPool(cfg.CAPath)
			if err != nil {
				return nil, err
			}
			tlsCfg.RootCAs = pool
		}
		return tlsCfg, nil
	default:
		return nil, fmt.Errorf("unsupported TLS mode %q", cfg.Mode)
	}
}

func loadCAPool(caPath string) (*x509.CertPool, error) {
	pemData, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read CA certificate %q: %w", caPath, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemData) {
		return nil, fmt.Errorf("no valid PEM certificates found in %q", caPath)
	}
	return pool, nil
}
