package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// BookDescriptionParts represents the three aspects of a book description
type BookDescriptionParts struct {
	Summary   string `json:"summary"`
	Technical string `json:"technical"`
	Usecase   string `json:"usecase"`
}

// GenerateBookDescription generates three description aspects for a book using Gemini
// Returns: [summary, technical, usecase]
// Uses the configured description model and system prompt (descModelName / descSystemPrompt)
func (c *Client) GenerateBookDescription(ctx context.Context, title, author string) ([]string, error) {
	if title == "" || author == "" {
		return nil, fmt.Errorf("title and author cannot be empty")
	}

	prompt := buildDescriptionPrompt(title, author)

	// Generate JSON content with guaranteed structure using the description-specific model & prompt
	response, err := c.GenerateJSONWithModel(ctx, c.descModelName, c.descSystemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to generate description: %w", err)
	}

	// Parse the response as JSON
	parts, err := parseDescriptionResponse(response)
	if err != nil {
		return nil, fmt.Errorf("failed to parse description response: %w", err)
	}

	// Return as slice of strings in order: summary, technical, usecase
	return []string{
		parts.Summary,
		parts.Technical,
		parts.Usecase,
	}, nil
}

// buildDescriptionPrompt constructs the prompt for book description generation
func buildDescriptionPrompt(title, author string) string {
	return fmt.Sprintf(`Please analyze the following book and generate a structured description in JSON format.

Book Title: %s
Book Author: %s

Generate three distinct descriptions:
1. "summary": A brief overview (2-3 sentences) of what the book is about
2. "technical": Technical details and key concepts covered in the book (2-3 sentences)
3. "usecase": Practical use cases and benefits for the reader (2-3 sentences)

Respond ONLY with valid JSON in this exact format (no markdown, no extra text):
{
  "summary": "...",
  "technical": "...",
  "usecase": "..."
}`, title, author)
}

// parseDescriptionResponse parses the JSON response from Gemini
func parseDescriptionResponse(response string) (*BookDescriptionParts, error) {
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

	var parts BookDescriptionParts
	if err := json.Unmarshal([]byte(response), &parts); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON response: %w (response: %s)", err, response)
	}

	// Validate all fields are non-empty
	if parts.Summary == "" || parts.Technical == "" || parts.Usecase == "" {
		return nil, fmt.Errorf("one or more description fields are empty")
	}

	return &parts, nil
}
