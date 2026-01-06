package service

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/repository/mysql"
	"book-rag-agent/internal/repository/vector"

	"github.com/google/uuid"
)

// IngestionService handles the workflow of generating descriptions and ingesting data
type IngestionService struct {
	mysqlRepo    *mysql.Client
	qdrantRepo   *vector.Client
	geminiClient *llm.Client
}

// NewIngestionService creates a new IngestionService instance
func NewIngestionService(mysqlRepo *mysql.Client, qdrantRepo *vector.Client, geminiClient *llm.Client) *IngestionService {
	return &IngestionService{
		mysqlRepo:    mysqlRepo,
		qdrantRepo:   qdrantRepo,
		geminiClient: geminiClient,
	}
}

// RunIngestion executes the complete ingestion pipeline
// Accepts an optional limit: if limit > 0, only process up to `limit` books
func (s *IngestionService) RunIngestion(ctx context.Context, limit int) error {
	log.Printf("Starting book description ingestion pipeline... (limit=%d, sequential processing)\n", limit)

	// Step 1: Get books with empty descriptions
	books, err := s.mysqlRepo.GetBooksWithEmptyDescription()
	if err != nil {
		return fmt.Errorf("failed to get books with empty descriptions: %w", err)
	}

	if len(books) == 0 {
		log.Println("No books with empty descriptions found. Skipping ingestion.")
		return nil
	}

	// Apply limit if provided
	if limit > 0 && len(books) > limit {
		books = books[:limit]
	}

	log.Printf("Found %d books to process\n", len(books))

	processedCount := 0

	// Step 2: Process each book
	for i, book := range books {
		log.Printf("\n[%d/%d] Processing: ID=%d, Title='%s', Author='%s'\n", i+1, len(books), book.ID, book.Title, book.Author)

		// Generate descriptions (sequential, one book at a time) with retry/backoff
		var descriptions []string
		err := s.retryWithBackoff(ctx, func() error {
			d, e := s.geminiClient.GenerateBookDescription(ctx, book.Title, book.Author)
			if e == nil {
				descriptions = d
			}
			return e
		})
		if err != nil {
			log.Printf("⚠️  Failed to generate description for book %d after retries: %v\n", book.ID, err)
			continue
		}

		log.Printf("✓ Generated 3 description aspects for book %d\n", book.ID)

		// **DEBUG: Wait after first book to confirm response received**
		if i == 0 {
			log.Printf("\n[DEBUG] ⏸️  Pausing after first book to confirm response received...\n")
			time.Sleep(3 * time.Second)
			log.Printf("[DEBUG] ▶️  Resuming processing...\n\n")
		}

		// Update MySQL with descriptions into separate columns: summary, technical, usecase
		bookDesc := mysql.BookDescriptionColumns{
			Summary:   descriptions[0],
			Technical: descriptions[1],
			Usecase:   descriptions[2],
		}

		if err := s.mysqlRepo.UpdateBookDescription(book.ID, bookDesc); err != nil {
			log.Printf("⚠️  Failed to update description in MySQL for book %d: %v\n", book.ID, err)
			continue
		}

		log.Printf("✓ Updated MySQL with descriptions for book %d\n", book.ID)

		// Generate embeddings and insert into Qdrant
		if err := s.ingestToQdrant(ctx, book.ID, descriptions); err != nil {
			log.Printf("⚠️  Failed to ingest to Qdrant for book %d: %v\n", book.ID, err)
			continue
		}

		log.Printf("✓ Successfully ingested book %d to Qdrant\n", book.ID)
		processedCount++

		// Rate limiting: Add delay between books to avoid API throttling (configurable)
		if i < len(books)-1 {
			delaySec := 2
			if v := os.Getenv("INGEST_DELAY_SECONDS"); v != "" {
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					delaySec = n
				}
			}
			log.Printf("⏳ Waiting %d seconds before next book (rate limiting)...\n", delaySec)
			time.Sleep(time.Duration(delaySec) * time.Second)
		}
	}

	log.Printf("\n✅ Ingestion complete. Processed %d/%d books successfully\n", processedCount, len(books))
	return nil
}

// ingestToQdrant handles embedding generation and Qdrant insertion
func (s *IngestionService) ingestToQdrant(ctx context.Context, bookID uint, descriptions []string) error {
	chunkTypes := []string{"summary", "technical", "usecase"}

	for i, description := range descriptions {
		// Generate embedding for this description chunk with retry/backoff
		var embedding []float32
		err := s.retryWithBackoff(ctx, func() error {
			e, er := s.geminiClient.EmbedText(ctx, description)
			if er == nil {
				embedding = e
			}
			return er
		})
		if err != nil {
			return fmt.Errorf("failed to embed chunk %s: %w", chunkTypes[i], err)
		}

		// Generate unique point ID
		pointID := uint64(uuid.New().ID())

		// Create payload with metadata
		payload := map[string]interface{}{
			"book_id":      bookID,
			"chunk_type":   chunkTypes[i],
			"content_text": description,
		}

		// Upsert to Qdrant with retry/backoff
		if err := s.retryWithBackoff(ctx, func() error {
			return s.qdrantRepo.UpsertPoint(ctx, pointID, embedding, payload)
		}); err != nil {
			return fmt.Errorf("failed to upsert point to Qdrant after retries: %w", err)
		}

		log.Printf("  ✓ Ingested chunk '%s' (Point ID: %d)", chunkTypes[i], pointID)
	}

	return nil
}

// retryWithBackoff retries fn up to configured attempts using exponential backoff with jitter
func (s *IngestionService) retryWithBackoff(ctx context.Context, fn func() error) error {
	maxRetries := 4
	baseDelay := 30 // seconds
	maxDelay := 600 // seconds

	if v := os.Getenv("LLM_MAX_RETRIES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			maxRetries = n
		}
	}
	if v := os.Getenv("LLM_RETRY_BASE_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			baseDelay = n
		}
	}

	rand.Seed(time.Now().UnixNano())

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		// If not retryable, return immediately
		if !isRetryableError(err) {
			return err
		}
		if attempt == maxRetries {
			break
		}
		// compute exponential backoff with jitter
		wait := baseDelay * (1 << attempt)
		if wait > maxDelay {
			wait = maxDelay
		}
		// add jitter up to baseDelay seconds
		jitter := rand.Intn(baseDelay + 1)
		wait += jitter
		log.Printf("⚠️  Retry attempt %d/%d after error: %v (sleep %ds)\n", attempt+1, maxRetries, err, wait)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(wait) * time.Second):
		}
	}
	return lastErr
}

// RunParallelIngestion executes ingestion with parallel workers
// Uses worker pool pattern to parallelize description generation while respecting rate limits
func (s *IngestionService) RunParallelIngestion(ctx context.Context, limit int) error {
	log.Printf("Starting parallel book description ingestion pipeline... (limit=%d, worker pool mode)\n", limit)

	// Step 1: Get books with empty descriptions
	books, err := s.mysqlRepo.GetBooksWithEmptyDescription()
	if err != nil {
		return fmt.Errorf("failed to get books with empty descriptions: %w", err)
	}

	if len(books) == 0 {
		log.Println("No books with empty descriptions found. Skipping ingestion.")
		return nil
	}

	// Apply limit if provided
	if limit > 0 && len(books) > limit {
		books = books[:limit]
	}

	log.Printf("Found %d books to process\n", len(books))

	// Get worker count from environment
	workerCount := 3
	if v := os.Getenv("WORKER_COUNT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			workerCount = n
		}
	}

	log.Printf("Spawning %d worker goroutines\n", workerCount)

	// Create channels for work distribution
	workChan := make(chan mysql.Book, workerCount)
	var wg sync.WaitGroup
	var processedMutex sync.Mutex
	processedCount := 0

	// Start worker goroutines
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for book := range workChan {
				// Generate descriptions
				var descriptions []string
				err := s.retryWithBackoff(ctx, func() error {
					d, e := s.geminiClient.GenerateBookDescription(ctx, book.Title, book.Author)
					if e == nil {
						descriptions = d
					}
					return e
				})
				if err != nil {
					log.Printf("[Worker %d] ⚠️  Failed to generate description for book %d: %v\n", workerID, book.ID, err)
					continue
				}

				log.Printf("[Worker %d] ✓ Generated 3 description aspects for book %d\n", workerID, book.ID)

				// Update MySQL with descriptions
				bookDesc := mysql.BookDescriptionColumns{
					Summary:   descriptions[0],
					Technical: descriptions[1],
					Usecase:   descriptions[2],
				}

				if err := s.mysqlRepo.UpdateBookDescription(book.ID, bookDesc); err != nil {
					log.Printf("[Worker %d] ⚠️  Failed to update MySQL for book %d: %v\n", workerID, book.ID, err)
					continue
				}

				// Generate embeddings and insert into Qdrant
				if err := s.ingestToQdrant(ctx, book.ID, descriptions); err != nil {
					log.Printf("[Worker %d] ⚠️  Failed to ingest to Qdrant for book %d: %v\n", workerID, book.ID, err)
					continue
				}

				log.Printf("[Worker %d] ✓ Successfully ingested book %d to Qdrant\n", workerID, book.ID)

				processedMutex.Lock()
				processedCount++
				processedMutex.Unlock()
			}
		}(w)
	}

	// Distribute work to workers
	go func() {
		for _, book := range books {
			workChan <- book
		}
		close(workChan)
	}()

	// Wait for all workers to complete
	wg.Wait()

	log.Printf("\n✅ Ingestion complete. Processed %d/%d books successfully\n", processedCount, len(books))
	return nil
}

func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	l := strings.ToLower(err.Error())
	if strings.Contains(l, "429") || strings.Contains(l, "quota") || strings.Contains(l, "rate limit") || strings.Contains(l, "quotafailure") {
		return true
	}
	// network/temporary errors heuristics
	if strings.Contains(l, "timeout") || strings.Contains(l, "temporary") || strings.Contains(l, "connection reset") {
		return true
	}
	return false
}
