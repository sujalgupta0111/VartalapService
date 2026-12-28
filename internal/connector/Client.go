package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(baseUrl string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseUrl, "/"),
		HTTPClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Common HTTP request handler
func (c *Client) request(ctx context.Context, method string, endpoint string, headers map[string]string, requestBody any, responseBody any) error {
	// Convert request body into JSON when provided
	var body io.Reader
	if requestBody != nil {
		jsonData, err := json.Marshal(requestBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(jsonData)
	}

	// Create full API URL
	fullURL := c.BaseURL + "/" + strings.TrimLeft(endpoint, "/")
	fmt.Println("Request URL:", fullURL)

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, method, fullURL, body)
	if err != nil {
		return err
	}

	// Set headers dynamically
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	// Call UserService
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Check HTTP status
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		errMsg := strings.TrimSpace(string(respBody))
		if errMsg != "" {
			return fmt.Errorf("userservice returned status %d: %s", resp.StatusCode, errMsg)
		}
		return fmt.Errorf("userservice returned status: %d", resp.StatusCode)
	}

	// Decode JSON response
	if responseBody != nil && resp.StatusCode != http.StatusNoContent {
		if err = json.NewDecoder(resp.Body).Decode(responseBody); err != nil {
			return fmt.Errorf("failed to decode userservice response: %w", err)
		}
	}

	return nil
}

// GET API
func (c *Client) Get(ctx context.Context, endpoint string, headers map[string]string, responseBody any) error {
	return c.request(ctx, http.MethodGet, endpoint, headers, nil, responseBody)
}

// POST API
func (c *Client) Post(ctx context.Context, endpoint string, headers map[string]string, requestBody any, responseBody any) error {
	return c.request(ctx, http.MethodPost, endpoint, headers, requestBody, responseBody)
}

// Put API
func (c *Client) Put(ctx context.Context, endpoint string, headers map[string]string, requestBody any, responseBody any) error {
	return c.request(ctx, http.MethodPut, endpoint, headers, requestBody, responseBody)
}

// PATCH API
func (c *Client) PATCH(ctx context.Context, endpoint string, headers map[string]string, requestBody any, responseBody any) error {
	return c.request(ctx, http.MethodPatch, endpoint, headers, requestBody, responseBody)
}

// DELETE API
func (c *Client) DELETE(ctx context.Context, endpoint string, headers map[string]string, requestBody any, responseBody any) error {
	return c.request(ctx, http.MethodDelete, endpoint, headers, requestBody, responseBody)
}
