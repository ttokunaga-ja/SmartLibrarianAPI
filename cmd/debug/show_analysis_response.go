//go:build ignore
// +build ignore

package main

import (
	"book-rag-agent/internal/llm"
	"context"
	"fmt"
)

func main() {
	ctx := context.Background()
	c, _ := llm.NewMockClient(ctx)
	prompt := `Analyze the following user query and extract:
1. keywords: Array of search keywords relevant to the book recommendation
2. max_price: Optional maximum price in JPY

User Query: "JavaScript programming books"

Respond ONLY with valid JSON (no markdown, no extra text):
{
  "keywords": ["keyword1", "keyword2", ...],
  "max_price": 3000
}

If no price is mentioned, omit the max_price field.`

	resp, err := c.GenerateJSON(ctx, prompt)
	if err != nil {
		panic(err)
	}
	fmt.Println("MOCK RESPONSE:\n", resp)
}
