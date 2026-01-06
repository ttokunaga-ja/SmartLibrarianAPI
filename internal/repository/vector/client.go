package vector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client represents the Qdrant vector database client
type Client struct {
	baseURL string
	http    *http.Client
}

const (
	// CollectionName is the name of the collection for book knowledge
	CollectionName = "books_knowledge"
	// VectorSize is the dimension of embeddings (Gemini embedding model outputs 768 dimensions)
	VectorSize uint64 = 768
)

// CollectionInfo represents Qdrant collection information
type CollectionInfo struct {
	Status string                `json:"status"`
	Result *CollectionInfoResult `json:"result"`
}

type CollectionInfoResult struct {
	PointsCount  uint64  `json:"points_count"`
	VectorsCount *uint64 `json:"vectors_count"`
}

// UpsertRequest represents a request to upsert points
type UpsertRequest struct {
	Points []*PointStruct `json:"points"`
	Wait   bool           `json:"wait"`
}

// PointStruct represents a point in the vector database
type PointStruct struct {
	ID      uint64                 `json:"id"`
	Vector  []float32              `json:"vector"`
	Payload map[string]interface{} `json:"payload"`
}

// ScoredPoint represents a search result
type ScoredPoint struct {
	ID      uint64                 `json:"id"`
	Score   float32                `json:"score"`
	Payload map[string]interface{} `json:"payload"`
}

// SearchResults represents the response from a search query
type SearchResults struct {
	Status string         `json:"status"`
	Result []*ScoredPoint `json:"result"`
}

// NewQdrantClient creates and returns a new Qdrant client instance
// host format: "localhost:6333" or "qdrant:6333" in Docker
func NewQdrantClient(host string) (*Client, error) {
	if host == "" {
		host = "localhost"
	}

	baseURL := fmt.Sprintf("http://%s:6333", host)

	c := &Client{
		baseURL: baseURL,
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.healthCheck(ctx); err != nil {
		return nil, fmt.Errorf("failed to connect to Qdrant: %w", err)
	}

	// Initialize collection if it doesn't exist
	if err := c.initializeCollection(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize collection: %w", err)
	}

	return c, nil
}

// healthCheck verifies the connection to Qdrant
func (c *Client) healthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/collections", c.baseURL), nil)
	if err != nil {
		return err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check failed with status %d", resp.StatusCode)
	}

	return nil
}

// initializeCollection checks if the collection exists, and creates it if not
func (c *Client) initializeCollection(ctx context.Context) error {
	// Check if collection exists
	info, err := c.GetCollectionInfo(ctx)
	if err == nil && info != nil {
		// Collection exists
		return nil
	}

	// Collection doesn't exist, create it
	return c.createCollection(ctx)
}

// createCollection creates a new Qdrant collection with specified parameters
func (c *Client) createCollection(ctx context.Context) error {
	createPayload := map[string]interface{}{
		"vectors": map[string]interface{}{
			"size":     VectorSize,
			"distance": "Cosine",
		},
	}

	body, err := json.Marshal(createPayload)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/collections/%s", c.baseURL, CollectionName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("failed to create collection: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to create collection, status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	return nil
}

// UpsertPoint inserts or updates a point in the collection
func (c *Client) UpsertPoint(ctx context.Context, pointID uint64, vector []float32, payload map[string]interface{}) error {
	points := []*PointStruct{
		{
			ID:      pointID,
			Vector:  vector,
			Payload: payload,
		},
	}

	upsertReq := &UpsertRequest{
		Points: points,
		Wait:   true,
	}

	body, err := json.Marshal(upsertReq)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/collections/%s/points", c.baseURL, CollectionName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("failed to upsert point: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to upsert point, status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	return nil
}

// SearchPoints performs a vector similarity search in the collection
func (c *Client) SearchPoints(ctx context.Context, vector []float32, limit uint64, scoreThreshold *float32, filter map[string]interface{}) ([]*ScoredPoint, error) {
	searchPayload := map[string]interface{}{
		"vector":       vector,
		"limit":        limit,
		"with_payload": true,
		"with_vectors": false,
	}

	if scoreThreshold != nil {
		searchPayload["score_threshold"] = *scoreThreshold
	}

	if filter != nil {
		searchPayload["filter"] = filter
	}

	body, err := json.Marshal(searchPayload)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/collections/%s/points/search", c.baseURL, CollectionName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to search points: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to search points, status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var results SearchResults
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return nil, fmt.Errorf("failed to decode search results: %w", err)
	}

	return results.Result, nil
}

// GetCollectionInfo returns information about the collection
func (c *Client) GetCollectionInfo(ctx context.Context) (*CollectionInfoResult, error) {
	url := fmt.Sprintf("%s/collections/%s", c.baseURL, CollectionName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get collection info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collection not found or error: status %d", resp.StatusCode)
	}

	var info CollectionInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("failed to decode collection info: %w", err)
	}

	return info.Result, nil
}

// Close closes the Qdrant client connection (no-op for HTTP client)
func (c *Client) Close() error {
	return nil
}
