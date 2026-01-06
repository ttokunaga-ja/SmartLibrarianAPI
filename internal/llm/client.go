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

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

const (
	// DefaultModelName is the default Gemini model identifier
	DefaultModelName = "models/gemini-2.5-flash"
	// DefaultEmbeddingModel is the default Gemini embedding model identifier
	DefaultEmbeddingModel = "models/gemini-embedding-001"
)

// Client represents the Gemini API client for text generation and embeddings
type Client struct {
	client         *genai.Client
	modelName      string
	embeddingModel string
	isMock         bool

	// New separate models & prompts for description generation (batch) and recommendation (response)
	descModelName    string
	respModelName    string
	descSystemPrompt string
	respSystemPrompt string
}

// NewGenAIClient creates and returns a new Gemini API client instance
// It reads model configuration from environment variables with sensible defaults.

func loadSystemPrompt(envKey, fileEnvKey string) (string, error) {
	filePath := os.Getenv(fileEnvKey)
	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			if os.Getenv("APP_ENV") == "production" {
				return "", fmt.Errorf("prompt file %s could not be read: %w", filePath, err)
			}
			fmt.Printf("⚠️ Could not read prompt file %s: %v; falling back to env var %s\n", filePath, err, envKey)
		} else {
			if len(data) > 64*1024 {
				fmt.Printf("⚠️ prompt file %s is larger than 64KB; truncating\n", filePath)
				data = data[:64*1024]
			}
			return string(data), nil
		}
	}

	if v := os.Getenv(envKey); v != "" {
		return v, nil
	}
	return "", nil
}

func NewGenAIClient(ctx context.Context, apiKey string) (*Client, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	// Create client with API key
	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	// Read base model names from environment (fallback to defaults)
	modelName := os.Getenv("GEMINI_MODEL_NAME")
	if modelName == "" {
		modelName = DefaultModelName
	}
	emModel := os.Getenv("GEMINI_EMBEDDING_MODEL")
	if emModel == "" {
		emModel = DefaultEmbeddingModel
	}

	// Read description and response specific models and prompts

	descModel := os.Getenv("GEMINI_DESC_MODEL_NAME")
	if descModel == "" {
		descModel = modelName
	}
	respModel := os.Getenv("GEMINI_RESP_MODEL_NAME")
	if respModel == "" {
		respModel = modelName
	}
	// Load system prompts from files if provided; fall back to env vars

	descPrompt, err := loadSystemPrompt("GEMINI_DESC_SYSTEM_PROMPT", "GEMINI_DESC_SYSTEM_PROMPT_FILE")
	if err != nil {
		return nil, err
	}
	respPrompt, err := loadSystemPrompt("GEMINI_RESP_SYSTEM_PROMPT", "GEMINI_RESP_SYSTEM_PROMPT_FILE")
	if err != nil {
		return nil, err
	}
	// Validate availability of configured models (generative & embedding)
	if client.GenerativeModel(descModel) == nil {
		return nil, fmt.Errorf("configured description model %s is not available; please verify GEMINI_DESC_MODEL_NAME", descModel)
	}
	if client.GenerativeModel(respModel) == nil {
		return nil, fmt.Errorf("configured response model %s is not available; please verify GEMINI_RESP_MODEL_NAME", respModel)
	}
	if client.EmbeddingModel(emModel) == nil {
		return nil, fmt.Errorf("configured embedding model %s is not available; please verify GEMINI_EMBEDDING_MODEL", emModel)
	}

	// Log chosen model names
	fmt.Printf("🔧 Gemini models configured: desc=%s resp=%s (embedding: %s)\n", descModel, respModel, emModel)

	return &Client{
		client:           client,
		modelName:        modelName,
		embeddingModel:   emModel,
		descModelName:    descModel,
		respModelName:    respModel,
		descSystemPrompt: descPrompt,
		respSystemPrompt: respPrompt,
	}, nil
}

// DescModelName returns the configured description model name
func (c *Client) DescModelName() string {
	return c.descModelName
}

// RespModelName returns the configured response model name
func (c *Client) RespModelName() string {
	return c.respModelName
}

// DescSystemPrompt returns the configured description system prompt
func (c *Client) DescSystemPrompt() string {
	return c.descSystemPrompt
}

// RespSystemPrompt returns the configured response system prompt
func (c *Client) RespSystemPrompt() string {
	return c.respSystemPrompt
}

// GenerateText generates text using the Gemini model
func (c *Client) GenerateText(ctx context.Context, prompt string) (string, error) {
	if prompt == "" {
		return "", fmt.Errorf("prompt cannot be empty")
	}

	// Mock client behavior
	if c.isMock {
		return fmt.Sprintf("Mock answer: %s", prompt), nil
	}

	model := c.client.GenerativeModel(c.modelName)
	if model == nil {
		return "", fmt.Errorf("failed to get model: %s", c.modelName)
	}

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate content: %w", err)
	}

	if resp == nil || len(resp.Candidates) == 0 {
		return "", fmt.Errorf("empty response from model")
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil || len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("empty content in response")
	}

	// Extract text from response
	var result string
	for _, part := range candidate.Content.Parts {
		if textPart, ok := part.(genai.Text); ok {
			result += string(textPart)
		}
	}

	return result, nil
}

// GenerateJSON generates JSON structured text using the Gemini model (default model)
func (c *Client) GenerateJSON(ctx context.Context, prompt string) (string, error) {
	return c.GenerateJSONWithModel(ctx, c.modelName, "", prompt)
}

// GenerateJSONWithModel generates JSON using a specific generative model and optional system prompt (system prompt is prefixed to user prompt)
func (c *Client) GenerateJSONWithModel(ctx context.Context, modelName string, systemPrompt string, prompt string) (string, error) {
	if prompt == "" {
		return "", fmt.Errorf("prompt cannot be empty")
	}

	// Mock behavior
	if c.isMock {
		// If it's an analysis or recommendation prompt, mock handler will inspect content
		return mockGenerateJSONResponse(systemPrompt + "\n" + prompt), nil
	}

	model := c.client.GenerativeModel(modelName)
	if model == nil {
		return "", fmt.Errorf("failed to get model: %s", modelName)
	}

	// Enable JSON mode
	model.ResponseMIMEType = "application/json"

	fullPrompt := prompt
	if systemPrompt != "" {
		fullPrompt = systemPrompt + "\n" + prompt
	}

	// Debug log: show request details
	fmt.Printf("\n[DEBUG] GenerateJSONWithModel Request\n")
	fmt.Printf("  Model: %s\n", modelName)
	fmt.Printf("  Response MIME Type: application/json\n")
	fmt.Printf("  System Prompt Length: %d chars\n", len(systemPrompt))
	fmt.Printf("  User Prompt Length: %d chars\n", len(prompt))
	fmt.Printf("  Full Prompt (first 200 chars): %s...\n", truncate(fullPrompt, 200))

	resp, err := model.GenerateContent(ctx, genai.Text(fullPrompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate JSON content: %w", err)
	}

	if resp == nil || len(resp.Candidates) == 0 {
		return "", fmt.Errorf("empty response from model")
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil || len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("empty content in response")
	}

	// Extract text from response
	var result string
	for _, part := range candidate.Content.Parts {
		if textPart, ok := part.(genai.Text); ok {
			result += string(textPart)
		}
	}

	// Debug log: show response details
	fmt.Printf("[DEBUG] GenerateJSONWithModel Response\n")
	fmt.Printf("  Status: SUCCESS\n")
	fmt.Printf("  Response Length: %d chars\n", len(result))
	fmt.Printf("  Response (first 300 chars): %s...\n", truncate(result, 300))
	fmt.Printf("  Usage: PromptTokens=%d, CandidateTokens=%d, TotalTokens=%d\n",
		resp.UsageMetadata.PromptTokenCount,
		resp.UsageMetadata.CandidatesTokenCount,
		resp.UsageMetadata.TotalTokenCount)
	fmt.Printf("[END REQUEST]\n\n")

	return result, nil
}

// truncate returns a string truncated to maxLen characters with ellipsis
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

// GenerateTextWithModel generates text using a specific generative model and optional system prompt
func (c *Client) GenerateTextWithModel(ctx context.Context, modelName string, systemPrompt string, prompt string) (string, error) {
	if prompt == "" {
		return "", fmt.Errorf("prompt cannot be empty")
	}

	if c.isMock {
		return fmt.Sprintf("Mock answer: %s", systemPrompt+" "+prompt), nil
	}

	model := c.client.GenerativeModel(modelName)
	if model == nil {
		return "", fmt.Errorf("failed to get model: %s", modelName)
	}

	fullPrompt := prompt
	if systemPrompt != "" {
		fullPrompt = systemPrompt + "\n" + prompt
	}

	resp, err := model.GenerateContent(ctx, genai.Text(fullPrompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate content: %w", err)
	}

	if resp == nil || len(resp.Candidates) == 0 {
		return "", fmt.Errorf("empty response from model")
	}

	candidate := resp.Candidates[0]
	if candidate.Content == nil || len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("empty content in response")
	}

	var result string
	for _, part := range candidate.Content.Parts {
		if textPart, ok := part.(genai.Text); ok {
			result += string(textPart)
		}
	}

	return result, nil
}

// EmbedText generates an embedding vector for the given text
// Returns a 768-dimensional embedding vector
func (c *Client) EmbedText(ctx context.Context, text string) ([]float32, error) {
	if text == "" {
		return nil, fmt.Errorf("text cannot be empty")
	}

	// Mock embedding
	if c.isMock {
		return mockEmbedding(text), nil
	}

	// Use REST API directly to ensure output_dimensionality=768 parameter is set
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY not set")
	}

	// Extract model name without "models/" prefix if present
	modelName := c.embeddingModel
	if len(modelName) > 7 && modelName[:7] == "models/" {
		modelName = modelName[7:]
	}

	// REST API endpoint for embedding
	endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:embedContent?key=%s", modelName, apiKey)

	// Create request JSON with output_dimensionality
	payload := map[string]interface{}{
		"model": c.embeddingModel,
		"content": map[string]interface{}{
			"parts": []map[string]interface{}{
				{"text": text},
			},
		},
		"outputDimensionality": 768, // Compress 3072-dim to 768-dim embeddings
	}

	// Marshal to JSON
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal embedding request: %w", err)
	}

	// Make HTTP POST request
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to call embedding API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("embedding API returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var respData struct {
		Embedding struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
	}

	err = json.NewDecoder(resp.Body).Decode(&respData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse embedding response: %w", err)
	}

	if len(respData.Embedding.Values) == 0 {
		return nil, fmt.Errorf("empty embedding response")
	}

	return respData.Embedding.Values, nil
}

// EmbedTexts generates embedding vectors for multiple texts
func (c *Client) EmbedTexts(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return [][]float32{}, nil
	}

	embeddings := make([][]float32, 0, len(texts))

	for _, text := range texts {
		embedding, err := c.EmbedText(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("failed to embed text '%s': %w", text[:min(len(text), 50)], err)
		}
		embeddings = append(embeddings, embedding)
	}

	return embeddings, nil
}

// Close closes the Gemini client connection
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	if c.client == nil {
		return nil
	}
	return c.client.Close()
}

// Getters for configured description/response model and prompts
func (c *Client) GetDescModelName() string {
	return c.descModelName
}

func (c *Client) GetRespModelName() string {
	return c.respModelName
}

func (c *Client) GetDescSystemPrompt() string {
	return c.descSystemPrompt
}

func (c *Client) GetRespSystemPrompt() string {
	return c.respSystemPrompt
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
