package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/service/search"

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

	// Create analyzer
	analyzer := search.NewAnalyzer(client)

	// Test queries
	testQueries := []string{
		"Web系プログラミング、予算3000円以内の入門書が欲しいです",
		"Javaを使って3Dグラフィックスを制御するための、詳細なリファレンスや技術仕様書を探しています。専門的な内容であれば、価格が6000円を超えていても問題ありません。",
		"最近リモートワークが増えたので、コンピュータを介した人間同士のコミュニケーションのあり方を理論的に学びたいです。ただし、具体的なプログラミングコードが中心の実用書ではなく、概念を解説した本が希望です。",
	}

	fmt.Println("=== STAGE 1: Query Analysis Tests ===\n")

	for i, query := range testQueries {
		fmt.Printf("--- Test %d ---\n", i+1)
		fmt.Printf("User Query: %s\n\n", query)

		analysis, err := analyzer.AnalyzeQuery(ctx, query)
		if err != nil {
			fmt.Printf("❌ Error: %v\n\n", err)
			continue
		}

		fmt.Printf("✅ Analysis Result:\n")
		fmt.Printf("  SearchQuery: %s\n", analysis.SearchQuery)
		fmt.Printf("  Filters:\n")
		fmt.Printf("    - MaxPrice: %d\n", analysis.Filters.MaxPrice)
		fmt.Printf("    - TargetLevel: %s\n", analysis.Filters.TargetLevel)
		fmt.Printf("    - ExcludedKeywords: %v\n", analysis.Filters.ExcludedKeywords)
		fmt.Printf("    - IsIntroductoryFocused: %v\n", analysis.Filters.IsIntroductoryFocused)
		fmt.Printf("\n")
	}

	fmt.Println("=== All Stage 1 tests completed ===")
}
