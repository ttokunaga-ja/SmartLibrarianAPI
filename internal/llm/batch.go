package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// BatchRequest represents a single request in a batch
type BatchRequest struct {
	CustomID string      `json:"custom_id"`
	Method   string      `json:"method"`
	URL      string      `json:"url"`
	Body     interface{} `json:"body"`
}

// BatchRequestBody represents the request body for generateContent
type BatchRequestBody struct {
	Contents          []interface{} `json:"contents"`
	SystemInstruction interface{}   `json:"system_instruction,omitempty"`
}

// BatchRequestContent represents a single content item
type BatchRequestContent struct {
	Role  string        `json:"role"`
	Parts []interface{} `json:"parts"`
}

// BatchRequestPart represents a part of content
type BatchRequestPart struct {
	Text string `json:"text"`
}

// BatchResponse represents a batch response
type BatchResponse struct {
	CustomID string      `json:"custom_id"`
	Response interface{} `json:"response"`
	Error    interface{} `json:"error,omitempty"`
}

// GenerateBatchDescriptionsRESTAPI generates descriptions for multiple books using Gemini Batch API (REST)
// Books: List of books with ID, Title, Author
// Returns: Map[book_id] -> descriptions array [summary, technical, usecase]
func (c *Client) GenerateBatchDescriptionsRESTAPI(ctx context.Context, books []struct {
	ID     uint
	Title  string
	Author string
}, modelName string, systemPrompt string) (map[uint][]string, error) {

	if len(books) == 0 {
		return nil, fmt.Errorf("no books provided for batch processing")
	}

	if modelName == "" {
		modelName = c.descModelName
	}
	if systemPrompt == "" {
		systemPrompt = c.descSystemPrompt
	}

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY not set")
	}

	// Create batch requests (REST format)
	var batchRequests []BatchRequest
	for _, book := range books {
		customID := fmt.Sprintf("book_%d", book.ID)

		// Construct prompt
		prompt := fmt.Sprintf(`書籍情報:
タイトル: %s
著者: %s

この書籍について、以下の3つの視点で詳細な解説文を生成し、JSON配列（文字列リスト）で出力してください：
1. 【概要・ターゲット】初心者向けか、全体的なテーマ、雰囲気
2. 【技術詳細】具体的な言語仕様、フレームワーク名、技術的キーワード
3. 【メリット・応用】読者がこれを得て何を解決できるか

出力形式: ["概要文", "技術文", "メリット文"]
Markdownフォーマットは不要です。純粋なJSON配列のみを出力してください。`, book.Title, book.Author)

		// Build the request body
		content := BatchRequestContent{
			Role: "user",
			Parts: []interface{}{
				BatchRequestPart{
					Text: prompt,
				},
			},
		}

		body := BatchRequestBody{
			Contents: []interface{}{content},
		}

		// Add system instruction if provided
		if systemPrompt != "" {
			body.SystemInstruction = map[string]interface{}{
				"parts": []map[string]string{
					{
						"text": systemPrompt,
					},
				},
			}
		}

		// Create batch request (REST format)
		req := BatchRequest{
			CustomID: customID,
			Method:   "POST",
			URL:      fmt.Sprintf("/v1beta/models/%s:generateContent", modelName),
			Body:     body,
		}

		batchRequests = append(batchRequests, req)
	}

	// Send batch request
	batchName, err := c.submitBatch(ctx, batchRequests, apiKey)
	if err != nil {
		return nil, fmt.Errorf("failed to submit batch: %w", err)
	}

	fmt.Printf("✅ Batch submitted with name: %s\n", batchName)

	// Poll for batch completion (with timeout)
	results, err := c.pollBatchResults(ctx, batchName, apiKey)
	if err != nil {
		return nil, fmt.Errorf("failed to get batch results: %w", err)
	}

	// Parse results and map to book IDs
	descriptions := make(map[uint][]string)
	for _, book := range books {
		customID := fmt.Sprintf("book_%d", book.ID)
		if result, ok := results[customID]; ok {
			if desc, err := parseBatchResponse(result); err == nil {
				descriptions[book.ID] = desc
			} else {
				fmt.Printf("⚠️  Failed to parse response for book %d: %v\n", book.ID, err)
			}
		}
	}

	return descriptions, nil
}

// submitBatch submits a batch of requests to Gemini Batch API
func (c *Client) submitBatch(ctx context.Context, requests []BatchRequest, apiKey string) (string, error) {
	batchPayload := map[string]interface{}{
		"requests": requests,
	}

	payloadBytes, err := json.Marshal(batchPayload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal batch payload: %w", err)
	}

	url := "https://generativelanguage.googleapis.com/v1beta/batches"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(payloadBytes))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send batch request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("batch submission failed (status %d): %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("failed to parse batch response: %w", err)
	}

	batchName, ok := result["name"].(string)
	if !ok {
		return "", fmt.Errorf("batch name not found in response")
	}

	return batchName, nil
}

// pollBatchResults polls the batch status and retrieves results
func (c *Client) pollBatchResults(ctx context.Context, batchName string, apiKey string) (map[string]interface{}, error) {
	apiKey = os.Getenv("GEMINI_API_KEY")
	maxAttempts := 360 // 30 minutes with 5-second intervals
	pollInterval := 5 * time.Second

	for attempt := 0; attempt < maxAttempts; attempt++ {
		// Check batch status
		statusURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/%s", batchName)
		statusReq, err := http.NewRequestWithContext(ctx, "GET", statusURL, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create status request: %w", err)
		}

		statusReq.Header.Set("x-goog-api-key", apiKey)

		client := &http.Client{Timeout: 10 * time.Second}
		statusResp, err := client.Do(statusReq)
		if err != nil {
			fmt.Printf("⚠️  Failed to check batch status: %v (attempt %d/%d)\n", err, attempt+1, maxAttempts)
			time.Sleep(pollInterval)
			continue
		}
		defer statusResp.Body.Close()

		statusBody, err := io.ReadAll(statusResp.Body)
		if err != nil {
			fmt.Printf("⚠️  Failed to read status response: %v\n", err)
			time.Sleep(pollInterval)
			continue
		}

		var statusResult map[string]interface{}
		if err := json.Unmarshal(statusBody, &statusResult); err != nil {
			fmt.Printf("⚠️  Failed to parse status response: %v\n", err)
			time.Sleep(pollInterval)
			continue
		}

		state, ok := statusResult["state"].(string)
		if !ok {
			state = "UNKNOWN"
		}

		fmt.Printf("📊 Batch %s state: %s (attempt %d/%d)\n", batchName, state, attempt+1, maxAttempts)

		if state == "COMPLETED" {
			// Retrieve results
			return c.getBatchResults(ctx, batchName, apiKey)
		} else if state == "FAILED" || state == "EXPIRED" {
			return nil, fmt.Errorf("batch processing failed with state: %s", state)
		}

		// Wait before next poll
		time.Sleep(pollInterval)
	}

	return nil, fmt.Errorf("batch processing timeout after %d attempts", maxAttempts)
}

// getBatchResults retrieves the results of a completed batch
func (c *Client) getBatchResults(ctx context.Context, batchName string, apiKey string) (map[string]interface{}, error) {
	resultsURL := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/%s/results", batchName)
	resultsReq, err := http.NewRequestWithContext(ctx, "GET", resultsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create results request: %w", err)
	}

	resultsReq.Header.Set("x-goog-api-key", apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resultsResp, err := client.Do(resultsReq)
	if err != nil {
		return nil, fmt.Errorf("failed to get batch results: %w", err)
	}
	defer resultsResp.Body.Close()

	resultsBody, err := io.ReadAll(resultsResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read results body: %w", err)
	}

	if resultsResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get results (status %d): %s", resultsResp.StatusCode, string(resultsBody))
	}

	// Parse JSONL format (newline-delimited JSON)
	resultsMap := make(map[string]interface{})

	// Split by newlines and parse each line
	lines := bytes.Split(resultsBody, []byte("\n"))
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}

		var batchResp BatchResponse
		if err := json.Unmarshal(line, &batchResp); err != nil {
			fmt.Printf("⚠️  Failed to parse result line: %v\n", err)
			continue
		}

		resultsMap[batchResp.CustomID] = batchResp.Response
	}

	return resultsMap, nil
}

// parseBatchResponse parses a batch response and extracts descriptions
func parseBatchResponse(respInterface interface{}) ([]string, error) {
	// Convert response to JSON
	respBytes, err := json.Marshal(respInterface)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal response: %w", err)
	}

	var respMap map[string]interface{}
	if err := json.Unmarshal(respBytes, &respMap); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Extract candidates
	candidates, ok := respMap["candidates"].([]interface{})
	if !ok || len(candidates) == 0 {
		return nil, fmt.Errorf("no candidates in response")
	}

	// Get first candidate
	firstCandidate, ok := candidates[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid candidate format")
	}

	// Get content
	content, ok := firstCandidate["content"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("no content in candidate")
	}

	// Get parts
	parts, ok := content["parts"].([]interface{})
	if !ok || len(parts) == 0 {
		return nil, fmt.Errorf("no parts in content")
	}

	// Get text from first part
	firstPart, ok := parts[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid part format")
	}

	text, ok := firstPart["text"].(string)
	if !ok {
		return nil, fmt.Errorf("no text in part")
	}

	// Parse JSON array
	var descriptions []string
	if err := json.Unmarshal([]byte(text), &descriptions); err != nil {
		return nil, fmt.Errorf("failed to parse descriptions JSON: %w", err)
	}

	if len(descriptions) != 3 {
		return nil, fmt.Errorf("expected 3 descriptions, got %d", len(descriptions))
	}

	return descriptions, nil
}
