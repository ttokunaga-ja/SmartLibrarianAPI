package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"book-rag-agent/internal/llm"

	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Printf("⚠️  Warning: Could not load .env file: %v", err)
	}

	ctx := context.Background()

	// Get API key
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		log.Fatal("❌ GEMINI_API_KEY not set")
	}

	// Create Gemini client
	client, err := llm.NewGenAIClient(ctx, apiKey)
	if err != nil {
		log.Fatalf("❌ Failed to create Gemini client: %v", err)
	}
	defer client.Close()

	// Test Query Analysis with GEMINI_ANALYSIS_MODEL
	fmt.Println("\n=== TEST 1: Query Analysis (Stage 1) ===")
	analysisModel := os.Getenv("GEMINI_ANALYSIS_MODEL")
	if analysisModel == "" {
		analysisModel = os.Getenv("GEMINI_MODEL_NAME")
	}
	fmt.Printf("[INFO] Using GEMINI_ANALYSIS_MODEL: %s\n", analysisModel)

	analysisPrompt := `You are a search intent analyzer. Extract the search query and any constraints from the user's request.

Respond ONLY with valid JSON in this format:
{
  "search_query": "extracted keywords for semantic search",
  "filters": {
    "max_price": <number or null>,
    "target_level": "beginner|intermediate|advanced",
    "excluded_keywords": ["keyword1", "keyword2"],
    "is_introductory_focused": true|false
  }
}

User Query: "Web系プログラミング、予算3000円以内の入門書が欲しいです"

Respond ONLY with valid JSON (no markdown, no extra text).`

	response, err := client.GenerateJSONWithModel(ctx, analysisModel, "", analysisPrompt)
	if err != nil {
		log.Fatalf("❌ Query analysis failed: %v", err)
	}
	fmt.Printf("[RESULT] Analysis Response:\n%s\n", response)

	// Test Recommendation Generation with GEMINI_RESPONSE_MODEL
	fmt.Println("\n=== TEST 2: Recommendation Generation (Stage 2) ===")
	responseModel := os.Getenv("GEMINI_RESPONSE_MODEL")
	if responseModel == "" {
		responseModel = os.Getenv("GEMINI_MODEL_NAME")
	}
	fmt.Printf("[INFO] Using GEMINI_RESPONSE_MODEL: %s\n", responseModel)

	recommendationPrompt := `You are a professional book curator specializing in programming books.
Generate a brief, persuasive Japanese recommendation for each book.

User Query: "Web系プログラミングの入門書"

## Input Data

[Book 1]
- ID: 5
- Title: JavaScript入門書
- Author: 山田太郎
- Price: ¥2500
- ISBN: 978-1234567890
- Matched Aspect: summary
- Relevance Score: 0.8234
- Match Context: JavaScriptはWeb開発の中核言語です

[Book 2]
- ID: 12
- Title: Reactで始めるモダンウェブ開発
- Author: 鈴木花子
- Price: ¥2800
- ISBN: 978-0987654321
- Matched Aspect: technical
- Relevance Score: 0.7856
- Match Context: Reactはフロントエンドフレームワークの第一選択肢です

Respond ONLY with valid JSON array (no markdown, no extra text).`

	response2, err := client.GenerateJSONWithModel(ctx, responseModel, "", recommendationPrompt)
	if err != nil {
		log.Fatalf("❌ Recommendation generation failed: %v", err)
	}
	fmt.Printf("[RESULT] Recommendation Response:\n%s\n", response2)

	fmt.Println("\n✅ All tests passed!")
}
