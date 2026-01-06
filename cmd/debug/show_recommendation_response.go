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
	prompt := `Based on the following search results and user query, generate personalized book recommendations.

User Query: Programming Android

Matched Books:

[Book 1]
- ID: 344
- Title: Programming Android: Java Programming for the New Generation of Mobile Devices
- Author: Zigurd Mednieks
- Price: ¥3733
- ISBN: 1234567890
- Matched Aspect: title
- Relevance Score: 0.1000
- Match Context: Programming Android

Please respond with a JSON array of recommendations in this format:
[
  {
    "book_id": <number>,
    "reason": "<Clear explanation (1-2 sentences) of why this book matches the user's interests>"
  }
]

Generate recommendations only for the books listed above. The "reason" should be specific to the matched aspect and explain the connection to the user's query.`

	resp, err := c.GenerateJSON(ctx, prompt)
	if err != nil {
		panic(err)
	}
	fmt.Println("MOCK RECOMMENDATIONS RESPONSE:\n", resp)
}
