package search

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/repository/mysql"
	"book-rag-agent/internal/repository/vector"
)

// SearchResult represents a book search result with score and metadata
type SearchResult struct {
	BookID           uint
	Title            string
	Author           string
	Price            int
	ISBN             string
	MatchedChunkType string // "summary", "technical", or "usecase"
	MatchedContent   string // The actual text that matched
	RelevanceScore   float32
}

// Retriever handles vector search and result aggregation
type Retriever struct {
	qdrantRepo   *vector.Client
	mysqlRepo    *mysql.Client
	geminiClient *llm.Client
}

// NewRetriever creates a new search retriever
func NewRetriever(qdrantRepo *vector.Client, mysqlRepo *mysql.Client, geminiClient *llm.Client) *Retriever {
	return &Retriever{
		qdrantRepo:   qdrantRepo,
		mysqlRepo:    mysqlRepo,
		geminiClient: geminiClient,
	}
}

// SearchBooks searches for books matching the query analysis
func (r *Retriever) SearchBooks(ctx context.Context, analysis *QueryAnalysis) ([]SearchResult, error) {
	if analysis.SearchQuery == "" {
		return nil, fmt.Errorf("no search query provided")
	}

	// Use the search query string directly
	searchText := analysis.SearchQuery

	// Generate embedding for the search query
	queryEmbedding, err := r.geminiClient.EmbedText(ctx, searchText)
	if err != nil {
		return nil, fmt.Errorf("failed to embed search query: %w", err)
	}

	// Create filter for price if specified (from analysis.Filters.MaxPrice)
	var filter map[string]interface{}
	if analysis.Filters.MaxPrice > 0 {
		filter = map[string]interface{}{
			"must": []map[string]interface{}{
				{
					"key":   "price",
					"range": map[string]interface{}{"lte": analysis.Filters.MaxPrice},
				},
			},
		}
	}

	// Search in Qdrant
	threshold := float32(0.3) // Similarity threshold
	points, err := r.qdrantRepo.SearchPoints(ctx, queryEmbedding, 50, &threshold, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to search Qdrant: %w", err)
	}

	if len(points) == 0 {
		log.Println("⚠ No results found in Qdrant; falling back to SQL title/author match")
		// Fallback: simple keyword search on title/author in MySQL
		db := r.mysqlRepo.GetDB()
		var books []mysql.Book
		keywords := strings.Fields(analysis.SearchQuery) // Split search query into keywords
		if len(keywords) > 0 {
			whereParts := make([]string, 0, len(keywords))
			args := make([]interface{}, 0, len(keywords)*2)
			for _, kw := range keywords {
				whereParts = append(whereParts, "title LIKE ? OR author LIKE ?")
				args = append(args, "%"+kw+"%", "%"+kw+"%")
			}
			qstr := strings.Join(whereParts, " OR ")
			db.Where(qstr, args...).Limit(10).Find(&books)
		}

		results := make([]SearchResult, 0, len(books))
		for _, b := range books {
			results = append(results, SearchResult{
				BookID:           b.ID,
				Title:            b.Title,
				Author:           b.Author,
				Price:            b.Price,
				ISBN:             b.ISBN,
				MatchedChunkType: "title",
				MatchedContent:   b.Title,
				RelevanceScore:   0.1,
			})
		}

		return results, nil
	}

	// Aggregate results by book_id, keeping the highest score
	bookResultMap := make(map[uint]*SearchResult)

	for _, point := range points {
		if point.Payload == nil {
			continue
		}

		// Extract book_id from payload
		bookIDVal, ok := point.Payload["book_id"]
		if !ok {
			continue
		}

		// Type assert to get bookID
		var bookID uint
		switch v := bookIDVal.(type) {
		case float64:
			bookID = uint(v)
		case int:
			bookID = uint(v)
		default:
			continue
		}

		// Apply price filter if specified
		if analysis.Filters.MaxPrice > 0 {
			if priceVal, ok := point.Payload["price"]; ok {
				var price int
				switch p := priceVal.(type) {
				case float64:
					price = int(p)
				case int:
					price = p
				}
				if price > analysis.Filters.MaxPrice {
					continue // Skip this point as it exceeds price limit
				}
			}
		}

		// Update or create book result entry using max score strategy
		if existing, exists := bookResultMap[bookID]; exists {
			// Only update if this point has a higher score
			if point.Score > existing.RelevanceScore {
				existing.RelevanceScore = point.Score
				if chunkType, ok := point.Payload["chunk_type"].(string); ok {
					existing.MatchedChunkType = chunkType
				}
				if content, ok := point.Payload["content_text"].(string); ok {
					existing.MatchedContent = content
				}
			}
		} else {
			// Create new entry
			result := &SearchResult{
				BookID:         bookID,
				RelevanceScore: point.Score,
			}

			if chunkType, ok := point.Payload["chunk_type"].(string); ok {
				result.MatchedChunkType = chunkType
			}
			if content, ok := point.Payload["content_text"].(string); ok {
				result.MatchedContent = content
			}

			bookResultMap[bookID] = result
		}
	}

	// Convert map to slice and fetch MySQL data
	results := make([]SearchResult, 0, len(bookResultMap))
	for bookID, result := range bookResultMap {
		// Fetch book details from MySQL
		book, err := r.mysqlRepo.GetBookByID(bookID)
		if err != nil {
			log.Printf("⚠ Failed to fetch book %d from MySQL: %v\n", bookID, err)
			continue
		}

		result.Title = book.Title
		result.Author = book.Author
		result.Price = book.Price
		result.ISBN = book.ISBN

		results = append(results, *result)
	}

	// Sort by relevance score (highest first)
	sort.Slice(results, func(i, j int) bool {
		return results[i].RelevanceScore > results[j].RelevanceScore
	})

	return results, nil
}
