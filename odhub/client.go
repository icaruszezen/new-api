package odhub

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
)

const (
	CreditsPerUSD           = 10000.0
	defaultClientTimeout    = 45 * time.Second
	defaultUploadPutTimeout = 120 * time.Second
)

type upstreamHTTPError struct {
	Op         string
	StatusCode int
	Body       string
}

func (e *upstreamHTTPError) Error() string {
	return fmt.Sprintf("%s HTTP %d: %s", e.Op, e.StatusCode, e.Body)
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, d)
}

// Client talks to the OpenDesign Cloud Media API (amr-link.open-design.ai).
type Client struct {
	BaseURL    string
	Proxy      string
	HTTPClient *http.Client
}

func NewClient(baseURL, proxy string) (*Client, error) {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBase == "" {
		trimmedBase = DefaultBaseURL
	}
	var httpClient *http.Client
	if strings.TrimSpace(proxy) != "" {
		var err error
		httpClient, err = service.GetHttpClientWithProxy(proxy)
		if err != nil {
			return nil, fmt.Errorf("create proxy http client failed: %w", err)
		}
	} else {
		httpClient = service.GetHttpClient()
		if httpClient == nil {
			httpClient = &http.Client{Timeout: defaultClientTimeout}
		}
	}
	return &Client{
		BaseURL:    trimmedBase,
		Proxy:      strings.TrimSpace(proxy),
		HTTPClient: httpClient,
	}, nil
}

func cloneClientStripCrossOriginAuth(base *http.Client, fallbackTimeout time.Duration) *http.Client {
	if base == nil {
		base = &http.Client{Timeout: fallbackTimeout}
	}
	clientCopy := *base
	baseCheckRedirect := base.CheckRedirect
	clientCopy.CheckRedirect = func(redirectReq *http.Request, via []*http.Request) error {
		if baseCheckRedirect != nil {
			if err := baseCheckRedirect(redirectReq, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		if len(via) > 0 && via[0].URL != nil && redirectReq.URL != nil {
			if !strings.EqualFold(redirectReq.URL.Host, via[0].URL.Host) ||
				!strings.EqualFold(redirectReq.URL.Scheme, via[0].URL.Scheme) {
				redirectReq.Header.Del("Authorization")
			}
		}
		return nil
	}
	return &clientCopy
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return cloneClientStripCrossOriginAuth(c.HTTPClient, defaultClientTimeout)
	}
	if hc := service.GetHttpClient(); hc != nil {
		return cloneClientStripCrossOriginAuth(hc, defaultClientTimeout)
	}
	return cloneClientStripCrossOriginAuth(nil, defaultClientTimeout)
}

func (c *Client) endpoint(path string) string {
	return strings.TrimRight(c.BaseURL, "/") + path
}

// UpstreamMediaModel represents one entry returned by GET /api/v1/media/models.
type UpstreamMediaModel struct {
	ID                      string         `json:"id"`
	Model                   string         `json:"model"`
	Kind                    string         `json:"kind"`
	DisplayName             string         `json:"display_name"`
	Description             string         `json:"description"`
	Enabled                 bool           `json:"enabled"`
	Capabilities            map[string]any `json:"capabilities"`
	RecommendedCapabilities []string       `json:"recommended_capabilities"`
}

func (m UpstreamMediaModel) ModelID() string {
	if strings.TrimSpace(m.ID) != "" {
		return strings.TrimSpace(m.ID)
	}
	return strings.TrimSpace(m.Model)
}

type upstreamModelsResponse struct {
	Models []UpstreamMediaModel `json:"models"`
}

// ListMediaModels calls GET /api/v1/media/models?include_all=true.
func (c *Client) ListMediaModels(ctx context.Context, apiKey string, includeAll bool) ([]UpstreamMediaModel, int, error) {
	ctx, cancel := withDefaultTimeout(ctx, defaultClientTimeout)
	defer cancel()

	path := "/api/v1/media/models"
	if includeAll {
		path += "?include_all=true"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint(path), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, resp.StatusCode, fmt.Errorf("upstream HTTP %d: %s", resp.StatusCode, truncateErrorBody(body))
	}

	var parsed upstreamModelsResponse
	if err := common.Unmarshal(body, &parsed); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("decode media models failed: %w", err)
	}
	return parsed.Models, resp.StatusCode, nil
}

// GetModelSchema calls GET /api/v1/media/models/{model}/schema.
func (c *Client) GetModelSchema(ctx context.Context, apiKey, modelID string) (map[string]any, error) {
	ctx, cancel := withDefaultTimeout(ctx, defaultClientTimeout)
	defer cancel()

	path := "/api/v1/media/models/" + url.PathEscape(strings.TrimSpace(modelID)) + "/schema"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint(path), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("upstream schema HTTP %d: %s", resp.StatusCode, truncateErrorBody(body))
	}

	var schema map[string]any
	if err := common.Unmarshal(body, &schema); err != nil {
		return nil, fmt.Errorf("decode model schema failed: %w", err)
	}
	return schema, nil
}

// KeyTestResult reports connectivity health for a single OpenDesign API key.
type KeyTestResult struct {
	Index      int    `json:"index"`
	MaskedKey  string `json:"masked_key"`
	OK         bool   `json:"ok"`
	StatusCode int    `json:"status_code"`
	LatencyMs  int64  `json:"latency_ms"`
	ModelCount int    `json:"model_count"`
	Error      string `json:"error,omitempty"`
}

func (c *Client) TestKey(ctx context.Context, index int, apiKey string) KeyTestResult {
	start := time.Now()
	models, statusCode, err := c.ListMediaModels(ctx, apiKey, false)
	latency := time.Since(start).Milliseconds()
	res := KeyTestResult{
		Index:      index,
		MaskedKey:  MaskAPIKey(apiKey),
		OK:         err == nil,
		StatusCode: statusCode,
		LatencyMs:  latency,
		ModelCount: len(models),
	}
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

// UpstreamEstimateResponse mirrors POST /api/v1/media/pricing/estimate.
type UpstreamEstimateResponse struct {
	Currency       string  `json:"currency"`
	Credits        int64   `json:"credits"`
	MinCredits     int64   `json:"min_credits"`
	MaxCredits     int64   `json:"max_credits"`
	USD            float64 `json:"usd"`
	Exact          bool    `json:"exact"`
	IsEstimate     bool    `json:"is_estimate"`
	WaiverApplied  bool    `json:"waiver_applied"`
	PriceVersion   string  `json:"price_version"`
	QuoteExpiresAt string  `json:"quote_expires_at"`
}

func (r *UpstreamEstimateResponse) ResolvedUSD() float64 {
	if r == nil {
		return 0
	}
	if r.USD > 0 {
		return r.USD
	}
	if r.Credits > 0 {
		return float64(r.Credits) / CreditsPerUSD
	}
	return 0
}

// EstimatePricing calls POST /api/v1/media/pricing/estimate.
func (c *Client) EstimatePricing(ctx context.Context, apiKey string, payload map[string]any) (*UpstreamEstimateResponse, error) {
	ctx, cancel := withDefaultTimeout(ctx, defaultClientTimeout)
	defer cancel()

	reqBytes, err := common.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/api/v1/media/pricing/estimate"), bytes.NewReader(reqBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("pricing estimate HTTP %d: %s", resp.StatusCode, truncateErrorBody(body))
	}

	var parsed UpstreamEstimateResponse
	if err := common.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode pricing estimate failed: %w", err)
	}
	return &parsed, nil
}

// UploadInitResponse captures Step 1 response from POST /api/v1/media/uploads.
type UploadInitResponse struct {
	AssetID                string            `json:"asset_id"`
	UploadURL              string            `json:"upload_url"`
	UploadHeaders          map[string]string `json:"upload_headers,omitempty"`
	UploadExpiresInSeconds float64           `json:"upload_expires_in_seconds,omitempty"`
}

// InitUpload executes Step 1 of the OpenDesign 3-step media upload flow.
func (c *Client) InitUpload(ctx context.Context, apiKey, mimeType string, sizeBytes int64) (*UploadInitResponse, error) {
	ctx, cancel := withDefaultTimeout(ctx, defaultClientTimeout)
	defer cancel()

	payload := map[string]any{
		"mime_type":  mimeType,
		"size_bytes": sizeBytes,
	}
	reqBytes, err := common.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/api/v1/media/uploads"), bytes.NewReader(reqBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, &upstreamHTTPError{Op: "upload init", StatusCode: resp.StatusCode, Body: truncateErrorBody(body)}
	}

	var parsed UploadInitResponse
	if err := common.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode upload init response failed: %w", err)
	}
	if strings.TrimSpace(parsed.AssetID) == "" || strings.TrimSpace(parsed.UploadURL) == "" {
		return nil, fmt.Errorf("upload init missing asset_id or upload_url")
	}
	return &parsed, nil
}

// UploadToSignedURL executes Step 2: PUT binary data to the presigned S3 URL.
// It explicitly omits any Authorization header so S3 signature validation succeeds.
func (c *Client) UploadToSignedURL(ctx context.Context, uploadURL string, uploadHeaders map[string]string, mimeType string, data []byte) error {
	ctx, cancel := withDefaultTimeout(ctx, defaultUploadPutTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	hasContentType := false
	for k, v := range uploadHeaders {
		if strings.EqualFold(k, "Authorization") {
			continue
		}
		if strings.EqualFold(k, "Content-Type") {
			hasContentType = true
		}
		req.Header.Set(k, v)
	}
	if !hasContentType && strings.TrimSpace(mimeType) != "" {
		req.Header.Set("Content-Type", mimeType)
	}
	// Guarantee Authorization is never sent to presigned S3 URLs.
	req.Header.Del("Authorization")
	req.ContentLength = int64(len(data))

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &upstreamHTTPError{Op: "upload PUT", StatusCode: resp.StatusCode, Body: truncateErrorBody(body)}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

// CommitUpload executes Step 3: POST /api/v1/media/uploads/{assetID}/commit.
func (c *Client) CommitUpload(ctx context.Context, apiKey, assetID string) error {
	ctx, cancel := withDefaultTimeout(ctx, defaultClientTimeout)
	defer cancel()

	path := "/api/v1/media/uploads/" + url.PathEscape(strings.TrimSpace(assetID)) + "/commit"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(path), bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &upstreamHTTPError{Op: "upload commit", StatusCode: resp.StatusCode, Body: truncateErrorBody(body)}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func truncateErrorBody(body []byte) string {
	s := strings.TrimSpace(string(body))
	if runes := []rune(s); len(runes) > 300 {
		return string(runes[:300]) + "..."
	}
	return s
}
