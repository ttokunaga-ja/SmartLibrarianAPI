package search

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"book-rag-agent/internal/llm"
)

// QueryAnalysis represents the extracted search query and filters
type QueryAnalysis struct {
	SearchQuery string       `json:"search_query"`
	Filters     QueryFilters `json:"filters,omitempty"`
}

// QueryFilters represents extracted filter conditions from user query
type QueryFilters struct {
	MaxPrice              int      `json:"max_price,omitempty"`
	TargetLevel           string   `json:"target_level,omitempty"` // "beginner", "intermediate", "advanced"
	ExcludedKeywords      []string `json:"excluded_keywords,omitempty"`
	IsIntroductoryFocused bool     `json:"is_introductory_focused,omitempty"`
}

// Analyzer handles user input analysis
type Analyzer struct {
	geminiClient *llm.Client
}

// NewAnalyzer creates a new query analyzer
func NewAnalyzer(geminiClient *llm.Client) *Analyzer {
	return &Analyzer{
		geminiClient: geminiClient,
	}
}

// AnalyzeQuery extracts search keywords and filters from user input
func (a *Analyzer) AnalyzeQuery(ctx context.Context, userQuery string) (*QueryAnalysis, error) {
	if userQuery == "" {
		return nil, fmt.Errorf("user query cannot be empty")
	}

	prompt := buildAnalysisPrompt(userQuery)

	// Get the analysis model from environment, fallback to default
	analysisModel := os.Getenv("GEMINI_ANALYSIS_MODEL")
	if analysisModel == "" {
		analysisModel = os.Getenv("GEMINI_MODEL_NAME")
		if analysisModel == "" {
			analysisModel = "models/gemini-2.5-flash" // Ultimate fallback
		}
	}
	fmt.Printf("[DEBUG] Using GEMINI_ANALYSIS_MODEL: %s\n", analysisModel)

	// Use GenerateJSON for structured output (no system prompt needed for analysis)
	response, err := a.geminiClient.GenerateJSONWithModel(ctx, analysisModel, "", prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to analyze query: %w", err)
	}

	// Parse the response
	var analysis QueryAnalysis
	if err := parseAnalysisResponse(response, &analysis); err != nil {
		return nil, fmt.Errorf("failed to parse analysis response: %w", err)
	}

	return &analysis, nil
}

// buildAnalysisPrompt constructs the prompt for query analysis
func buildAnalysisPrompt(userQuery string) string {
	// Load Stage 1 system prompt from file
	stage1PromptPath := os.Getenv("PROMPT_STAGE1_PATH")
	if stage1PromptPath == "" {
		stage1PromptPath = "docs/prompts/stage1_query_analyzer.txt"
	}

	fmt.Printf("[DEBUG] Attempting to load Stage 1 prompt from: %s\n", stage1PromptPath)

	systemPrompt := ""
	if content, err := os.ReadFile(stage1PromptPath); err == nil {
		systemPrompt = string(content) + "\n\n"
		fmt.Printf("[DEBUG] ✅ Successfully loaded Stage 1 prompt (%d bytes)\n", len(content))
	} else {
		fmt.Printf("[WARN] ❌ Failed to load Stage 1 prompt from %s: %v\n", stage1PromptPath, err)
		fmt.Printf("[DEBUG] Trying current working directory...\n")
		cwd, _ := os.Getwd()
		fmt.Printf("[DEBUG] Current working directory: %s\n", cwd)
	}

	fullPrompt := systemPrompt + fmt.Sprintf("User Query: \"%s\"\n\nRespond ONLY with valid JSON (no markdown, no extra text).", userQuery)
	fmt.Printf("[DEBUG] Full prompt preview (first 300 chars): %.300s\n", fullPrompt)
	return fullPrompt
}

// parseAnalysisResponse parses the JSON response from Gemini
func parseAnalysisResponse(response string, result *QueryAnalysis) error {
	// Clean up the response (remove markdown code blocks if present)
	response = strings.TrimSpace(response)
	if strings.HasPrefix(response, "```json") {
		response = strings.TrimPrefix(response, "```json")
		response = strings.TrimSuffix(response, "```")
		response = strings.TrimSpace(response)
	} else if strings.HasPrefix(response, "```") {
		response = strings.TrimPrefix(response, "```")
		response = strings.TrimSuffix(response, "```")
		response = strings.TrimSpace(response)
	}

	if err := json.Unmarshal([]byte(response), result); err != nil {
		fmt.Printf("[DEBUG] JSON unmarshal error: %v\n", err)
		fmt.Printf("[DEBUG] Response content: %s\n", response)
		return fmt.Errorf("failed to unmarshal JSON response: %w (response: %s)", err, response)
	}

	fmt.Printf("[DEBUG] Parsed analysis: SearchQuery='%s', Filters=%+v\n", result.SearchQuery, result.Filters)

	// Validate search_query is non-empty
	if result.SearchQuery == "" {
		return fmt.Errorf("no search_query extracted from query (response: %s)", response)
	}

	return nil
}
