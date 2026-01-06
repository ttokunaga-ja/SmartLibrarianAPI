package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/service/search"
)

// Recommendation represents a single book recommendation
type Recommendation struct {
	Rank           int     `json:"rank"`
	BookID         uint    `json:"book_id"`
	Title          string  `json:"title"`
	Author         string  `json:"author"`
	Price          int     `json:"price"`
	ISBN           string  `json:"isbn"`
	MatchedAspect  string  `json:"matched_aspect"` // "summary", "technical", or "usecase"
	RelevanceScore float32 `json:"relevance_score"`
	Reason         string  `json:"reason"`
}

// Responder generates natural language recommendations
type Responder struct {
	geminiClient *llm.Client
}

// NewResponder creates a new RAG responder
func NewResponder(geminiClient *llm.Client) *Responder {
	return &Responder{
		geminiClient: geminiClient,
	}
}

// GenerateRecommendations creates natural language recommendations for matching books
func (r *Responder) GenerateRecommendations(ctx context.Context, userQuery string, results []search.SearchResult, topN int) ([]Recommendation, error) {
	if len(results) == 0 {
		return []Recommendation{}, nil
	}

	// Limit to top N results
	if topN > 0 && len(results) > topN {
		results = results[:topN]
	}

	// Build context from search results
	context := buildRecommendationContext(userQuery, results)

	// Generate recommendations using the response-specific model & prompt
	prompt := buildRecommendationPrompt(context)

	// Get the response model from environment, fallback to default
	responseModel := os.Getenv("GEMINI_RESPONSE_MODEL")
	if responseModel == "" {
		responseModel = os.Getenv("GEMINI_MODEL_NAME")
		if responseModel == "" {
			responseModel = "models/gemini-2.5-flash" // Ultimate fallback
		}
	}
	fmt.Printf("[DEBUG] Using GEMINI_RESPONSE_MODEL: %s\n", responseModel)

	// Load Stage 2 system prompt from file if available
	stage2PromptPath := os.Getenv("PROMPT_STAGE2_PATH")
	if stage2PromptPath == "" {
		stage2PromptPath = "docs/prompts/stage2_recommendation_engine.txt"
	}

	systemPrompt := ""
	if content, err := os.ReadFile(stage2PromptPath); err == nil {
		systemPrompt = string(content)
	}

	recommendationsJSON, err := r.geminiClient.GenerateJSONWithModel(ctx, responseModel, systemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to generate recommendations: %w", err)
	}

	// Parse JSON response
	recommendations, err := parseRecommendationsResponse(recommendationsJSON, results)
	if err != nil {
		return nil, fmt.Errorf("failed to parse recommendations response: %w", err)
	}

	return recommendations, nil
}

// buildRecommendationContext builds the context for the LLM prompt
func buildRecommendationContext(userQuery string, results []search.SearchResult) string {
	var sb strings.Builder

	sb.WriteString("User Query: " + userQuery + "\n\n")
	sb.WriteString("Matched Books:\n")

	for i, result := range results {
		sb.WriteString(fmt.Sprintf("\n[Book %d]\n", i+1))
		sb.WriteString(fmt.Sprintf("- ID: %d\n", result.BookID))
		sb.WriteString(fmt.Sprintf("- Title: %s\n", result.Title))
		sb.WriteString(fmt.Sprintf("- Author: %s\n", result.Author))
		sb.WriteString(fmt.Sprintf("- Price: ¥%d\n", result.Price))
		sb.WriteString(fmt.Sprintf("- ISBN: %s\n", result.ISBN))
		sb.WriteString(fmt.Sprintf("- Matched Aspect: %s\n", result.MatchedChunkType))
		sb.WriteString(fmt.Sprintf("- Relevance Score: %.4f\n", result.RelevanceScore))
		sb.WriteString(fmt.Sprintf("- Match Context: %s\n", truncateText(result.MatchedContent, 200)))
	}

	return sb.String()
}

// buildRecommendationPrompt creates the prompt for generating recommendations
func buildRecommendationPrompt(context string) string {
	return fmt.Sprintf("## Input Data\n\n%s\n\nRespond ONLY with valid JSON array (no markdown, no extra text).", context)
}

// parseRecommendationsResponse parses the LLM JSON response
func parseRecommendationsResponse(jsonResponse string, results []search.SearchResult) ([]Recommendation, error) {
	// Clean markdown code blocks if present
	jsonResponse = strings.TrimSpace(jsonResponse)
	if strings.HasPrefix(jsonResponse, "```json") {
		jsonResponse = strings.TrimPrefix(jsonResponse, "```json")
		jsonResponse = strings.TrimSuffix(jsonResponse, "```")
		jsonResponse = strings.TrimSpace(jsonResponse)
	} else if strings.HasPrefix(jsonResponse, "```") {
		jsonResponse = strings.TrimPrefix(jsonResponse, "```")
		jsonResponse = strings.TrimSuffix(jsonResponse, "```")
		jsonResponse = strings.TrimSpace(jsonResponse)
	}

	// Parse JSON array
	var rawRecommendations []map[string]interface{}
	if err := json.Unmarshal([]byte(jsonResponse), &rawRecommendations); err != nil {
		return nil, fmt.Errorf("failed to unmarshal recommendations: %w", err)
	}

	// Create a map of results by book_id for quick lookup
	resultMap := make(map[uint]*search.SearchResult)
	for i := range results {
		resultMap[results[i].BookID] = &results[i]
	}

	// Build recommendations with full details
	recommendations := make([]Recommendation, 0, len(rawRecommendations))
	for rank, rawRec := range rawRecommendations {
		bookIDVal, ok := rawRec["book_id"]
		if !ok {
			continue
		}

		var bookID uint
		switch v := bookIDVal.(type) {
		case float64:
			bookID = uint(v)
		case int:
			bookID = uint(v)
		}

		result, exists := resultMap[bookID]
		if !exists {
			continue
		}

		reason, _ := rawRec["reason"].(string)

		rec := Recommendation{
			Rank:           rank + 1,
			BookID:         bookID,
			Title:          result.Title,
			Author:         result.Author,
			Price:          result.Price,
			ISBN:           result.ISBN,
			MatchedAspect:  result.MatchedChunkType,
			RelevanceScore: result.RelevanceScore,
			Reason:         reason,
		}

		recommendations = append(recommendations, rec)
	}

	return recommendations, nil
}

// truncateText limits text to a maximum length
func truncateText(text string, maxLength int) string {
	if len(text) <= maxLength {
		return text
	}
	return text[:maxLength] + "..."
}
