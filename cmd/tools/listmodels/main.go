package main

import (
	"context"
	"fmt"
	"os"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

func main() {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		fmt.Println("GEMINI_API_KEY is not set")
		return
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		fmt.Printf("failed to create client: %v\n", err)
		return
	}

	iter := client.ListModels(ctx)
	for {
		m, err := iter.Next()
		if err != nil {
			if err.Error() == "iterator: done" {
				break
			}
			fmt.Printf("ListModels iteration error: %v\n", err)
			return
		}
		fmt.Printf("Model: %s\n  DisplayName: %s\n  Description: %s\n  SupportedGenerationMethods: %v\n\n", m.Name, m.DisplayName, m.Description, m.SupportedGenerationMethods)
	}
}
