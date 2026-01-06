package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"strings"
)

// NewMockClient returns a mock Gemini client for offline testing
func NewMockClient(ctx context.Context) (*Client, error) {
	return &Client{
		client:         nil,
		modelName:      "mock",
		embeddingModel: "mock",
		isMock:         true,
	}, nil
}

// mockGenerateJSONResponse builds a mock JSON description based on the prompt
func mockGenerateJSONResponse(prompt string) string {
	// If this is an analysis prompt, produce search_query and optional filters
	if strings.Contains(prompt, "Analyze the following user query") {
		// Extract the quoted user query
		start := strings.Index(prompt, "User Query:")
		q := ""
		if start >= 0 {
			sub := prompt[start:]
			firstQuote := strings.Index(sub, "\"")
			if firstQuote >= 0 {
				rest := sub[firstQuote+1:]
				secondQuote := strings.Index(rest, "\"")
				if secondQuote >= 0 {
					q = rest[:secondQuote]
				}
			}
		}

		// Simple keyword extraction: join important words for search_query
		kw := []string{}
		for _, w := range strings.Fields(q) {
			w = strings.Trim(w, ",.!?()[]")
			if len(w) > 3 {
				kw = append(kw, strings.ToLower(w))
			}
		}
		if len(kw) == 0 {
			kw = []string{"general"}
		}

		// Build analysis response with new structure
		analysis := map[string]interface{}{
			"search_query": strings.Join(kw, " "),
			"filters": map[string]interface{}{
				"target_level":            "beginner",
				"is_introductory_focused": true,
				"excluded_keywords":       []string{},
			},
		}

		// Naive max_price detection
		if strings.Contains(q, "3000") {
			filters := analysis["filters"].(map[string]interface{})
			filters["max_price"] = 3000
		} else if strings.Contains(q, "2000") {
			filters := analysis["filters"].(map[string]interface{})
			filters["max_price"] = 2000
		} else if strings.Contains(q, "6000") {
			filters := analysis["filters"].(map[string]interface{})
			filters["max_price"] = 6000
		}
		b, _ := json.Marshal(analysis)
		return string(b)
	}

	// Recommendation prompt: detect book IDs and return JSON array
	if strings.Contains(prompt, "## Input Data") || strings.Contains(prompt, "Matched Books:") {
		// Extract lines with "- ID: <number>"
		lines := strings.Split(prompt, "\n")
		recs := make([]map[string]interface{}, 0)
		for _, l := range lines {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "- ID:") {
				var id int
				_, err := fmt.Sscanf(l, "- ID: %d", &id)
				if err == nil {
					recs = append(recs, map[string]interface{}{
						"book_id": id,
						"reason":  fmt.Sprintf("Mocked reason for book %d based on matched aspect", id),
					})
				}
			}
		}
		if len(recs) == 0 {
			// Default single recommendation
			recs = append(recs, map[string]interface{}{
				"book_id": 1,
				"reason":  "Mocked reason: matches your query",
			})
		}
		b, _ := json.Marshal(recs)
		return string(b)
	}

	parts := map[string]string{
		"summary":   fmt.Sprintf("Mock summary generated from prompt: %.40s", prompt),
		"technical": fmt.Sprintf("Mock technical details from prompt: %.40s", prompt),
		"usecase":   fmt.Sprintf("Mock usecases from prompt: %.40s", prompt),
	}
	b, _ := json.Marshal(parts)
	return string(b)
}

// mockEmbedding produces a deterministic embedding vector of length VectorSize
func mockEmbedding(text string) []float32 {
	v := make([]float32, 768)
	// Use a simple hash to generate deterministic numbers
	h := fnv.New32a()
	h.Write([]byte(text))
	hv := h.Sum32()
	base := float32(hv%100) / 100.0
	for i := 0; i < 768; i++ {
		v[i] = base
	}
	return v
}
