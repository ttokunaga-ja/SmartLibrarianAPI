package main

import (
	"context"
	"fmt"
	"os"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/service/rag"
	"book-rag-agent/internal/service/search"

	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables with fresh session
	godotenv.Load()

	ctx := context.Background()

	// Get API key
	apiKey := os.Getenv("GEMINI_API_KEY")
	useMock := os.Getenv("USE_MOCK_LLM")

	fmt.Printf("\n=== REAL API TEST (Mock Disabled) ===\n")
	fmt.Printf("API Key: %s...\n", apiKey[:20])
	fmt.Printf("USE_MOCK_LLM: %s\n", useMock)

	// Create Gemini client
	client, err := llm.NewGenAIClient(ctx, apiKey)
	if err != nil {
		fmt.Printf("❌ Failed to create client: %v\n", err)
		return
	}
	defer client.Close()

	// Create analyzer
	analyzer := search.NewAnalyzer(client)
	responder := rag.NewResponder(client)

	// Test query
	testQuery := "Web系プログラミング、予算3000円以内の入門書が欲しいです"
	fmt.Printf("\n=== Test Query ===\n")
	fmt.Printf("Query: %s\n", testQuery)

	// Stage 1: Query Analysis
	fmt.Printf("\n=== STAGE 1: Query Analysis ===\n")
	analysis, err := analyzer.AnalyzeQuery(ctx, testQuery)
	if err != nil {
		fmt.Printf("❌ Analysis failed: %v\n", err)
		return
	}

	fmt.Printf("✅ Analysis successful:\n")
	fmt.Printf("   SearchQuery: %s\n", analysis.SearchQuery)
	fmt.Printf("   MaxPrice: %d\n", analysis.Filters.MaxPrice)
	fmt.Printf("   TargetLevel: %s\n", analysis.Filters.TargetLevel)
	fmt.Printf("   ExcludedKeywords: %v\n", analysis.Filters.ExcludedKeywords)
	fmt.Printf("   IsIntroductoryFocused: %v\n", analysis.Filters.IsIntroductoryFocused)

	// Stage 2: Recommendation Generation (with mock data)
	fmt.Printf("\n=== STAGE 2: Recommendation Generation ===\n")

	// Create dummy search results
	mockResults := []search.SearchResult{
		{
			BookID:           5,
			Title:            "JavaScript入門書",
			Author:           "山田太郎",
			Price:            2500,
			ISBN:             "978-1234567890",
			MatchedChunkType: "summary",
			RelevanceScore:   0.8234,
			MatchedContent:   "JavaScriptはWeb開発の中核言語です。本書では基礎から実践的なテクニックまで、段階的に学習できます。",
		},
		{
			BookID:           12,
			Title:            "Reactで始めるモダンウェブ開発",
			Author:           "鈴木花子",
			Price:            2800,
			ISBN:             "978-0987654321",
			MatchedChunkType: "technical",
			RelevanceScore:   0.7856,
			MatchedContent:   "Reactはフロントエンドフレームワークの第一選択肢です。コンポーネント設計からカスタムフック活用法まで解説。",
		},
	}

	recommendations, err := responder.GenerateRecommendations(ctx, testQuery, mockResults, 2)
	if err != nil {
		fmt.Printf("❌ Recommendation generation failed: %v\n", err)
		return
	}

	fmt.Printf("✅ Generated %d recommendations:\n", len(recommendations))
	for i, rec := range recommendations {
		fmt.Printf("\n   [%d] %s (¥%d)\n", i+1, rec.Title, rec.Price)
		fmt.Printf("       Author: %s\n", rec.Author)
		fmt.Printf("       Reason: %s\n", rec.Reason)
	}

	fmt.Printf("\n✅ End-to-End Test Completed Successfully!\n")
}
