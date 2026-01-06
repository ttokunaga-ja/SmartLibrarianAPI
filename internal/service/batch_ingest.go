package service

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/repository/mysql"
	"book-rag-agent/internal/repository/vector"
)

// BatchIngestionService handles batch processing of book descriptions
type BatchIngestionService struct {
	mysqlRepo    *mysql.Client
	qdrantRepo   *vector.Client
	geminiClient *llm.Client
}

// BookForBatch is a simplified book structure for batch processing
type BookForBatch struct {
	ID     uint
	Title  string
	Author string
}

// NewBatchIngestionService creates a new BatchIngestionService instance
func NewBatchIngestionService(mysqlRepo *mysql.Client, qdrantRepo *vector.Client, geminiClient *llm.Client) *BatchIngestionService {
	return &BatchIngestionService{
		mysqlRepo:    mysqlRepo,
		qdrantRepo:   qdrantRepo,
		geminiClient: geminiClient,
	}
}

// RunBatchIngestion executes ingestion using Gemini Batch API
func (s *BatchIngestionService) RunBatchIngestion(ctx context.Context, limit int) error {
	log.Printf("Starting batch ingestion pipeline (Gemini Batch API)... (limit=%d)\n", limit)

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

	log.Printf("Found %d books to process in batches\n", len(books))

	// Get batch size from environment
	batchSize := 20 // Default batch size
	if v := os.Getenv("BATCH_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			batchSize = n
		}
	}

	totalProcessed := 0

	// Process books in batches
	for batchStart := 0; batchStart < len(books); batchStart += batchSize {
		batchEnd := batchStart + batchSize
		if batchEnd > len(books) {
			batchEnd = len(books)
		}

		batch := books[batchStart:batchEnd]
		log.Printf("\n📦 Processing batch [%d-%d] of %d books\n", batchStart+1, batchEnd, len(books))

		// Convert to BatchBook format
		batchBooks := make([]struct {
			ID     uint
			Title  string
			Author string
		}, len(batch))
		for i, book := range batch {
			batchBooks[i] = struct {
				ID     uint
				Title  string
				Author string
			}{
				ID:     book.ID,
				Title:  book.Title,
				Author: book.Author,
			}
		}

		// Step 2: Call Batch API
		descriptions, err := s.geminiClient.GenerateBatchDescriptionsRESTAPI(ctx, batchBooks, "", "")
		if err != nil {
			log.Printf("⚠️  Batch processing failed: %v\n", err)
			continue
		}

		log.Printf("✅ Batch API returned descriptions for %d books\n", len(descriptions))

		// Step 3: Save to MySQL and Qdrant
		batchProcessed := 0
		for _, book := range batch {
			if descs, ok := descriptions[book.ID]; ok {
				// Update MySQL with descriptions
				bookDesc := mysql.BookDescriptionColumns{
					Summary:   descs[0],
					Technical: descs[1],
					Usecase:   descs[2],
				}

				if err := s.mysqlRepo.UpdateBookDescription(book.ID, bookDesc); err != nil {
					log.Printf("⚠️  Failed to update MySQL for book %d: %v\n", book.ID, err)
					continue
				}

				// Ingest to Qdrant
				if err := s.ingestToQdrant(ctx, book.ID, descs); err != nil {
					log.Printf("⚠️  Failed to ingest to Qdrant for book %d: %v\n", book.ID, err)
					continue
				}

				batchProcessed++
				totalProcessed++
				log.Printf("  ✓ Book %d processed successfully\n", book.ID)
			}
		}

		log.Printf("✅ Batch completed: %d/%d books processed\n", batchProcessed, len(batch))

		// Rate limiting between batches (Batch API doesn't require per-book delays)
		if batchEnd < len(books) {
			delaySec := 1 // Minimal delay since batch API is asynchronous
			if v := os.Getenv("BATCH_DELAY_SECONDS"); v != "" {
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					delaySec = n
				}
			}
			log.Printf("⏳ Waiting %d seconds before next batch...\n", delaySec)
			time.Sleep(time.Duration(delaySec) * time.Second)
		}
	}

	log.Printf("\n✅ Batch ingestion complete. Processed %d/%d books successfully\n", totalProcessed, len(books))
	return nil
}

// RunParallelBatchIngestion executes batch processing with parallel worker pool
// Uses a smaller batch size for Gemini Batch API, then processes multiple batches in parallel
func (s *BatchIngestionService) RunParallelBatchIngestion(ctx context.Context, limit int) error {
	log.Printf("Starting parallel batch ingestion pipeline (Gemini Batch API + Workers)... (limit=%d)\n", limit)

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

	// Get configuration
	batchSize := 20
	if v := os.Getenv("BATCH_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			batchSize = n
		}
	}

	workerCount := 3
	if v := os.Getenv("WORKER_COUNT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			workerCount = n
		}
	}

	// Split books into batches
	var batches [][]mysql.Book
	for i := 0; i < len(books); i += batchSize {
		end := i + batchSize
		if end > len(books) {
			end = len(books)
		}
		batches = append(batches, books[i:end])
	}

	log.Printf("Split into %d batches (size %d), processing with %d workers\n", len(batches), batchSize, workerCount)

	// Process batches in parallel with worker pool
	batchChan := make(chan []mysql.Book, len(batches))
	wg := sync.WaitGroup{}
	var processedMutex sync.Mutex
	totalProcessed := 0

	// Start workers
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for batch := range batchChan {
				log.Printf("[Worker %d] Processing batch of %d books\n", workerID, len(batch))

				// Convert to batch format
				batchBooks := make([]struct {
					ID     uint
					Title  string
					Author string
				}, len(batch))
				for i, book := range batch {
					batchBooks[i] = struct {
						ID     uint
						Title  string
						Author string
					}{
						ID:     book.ID,
						Title:  book.Title,
						Author: book.Author,
					}
				}

				// Call Batch API
				descriptions, err := s.geminiClient.GenerateBatchDescriptionsRESTAPI(ctx, batchBooks, "", "")
				if err != nil {
					log.Printf("[Worker %d] ⚠️  Batch API failed: %v\n", workerID, err)
					continue
				}

				log.Printf("[Worker %d] ✅ Batch API returned %d descriptions\n", workerID, len(descriptions))

				// Process results
				batchProcessed := 0
				for _, book := range batch {
					if descs, ok := descriptions[book.ID]; ok {
						// Update MySQL
						bookDesc := mysql.BookDescriptionColumns{
							Summary:   descs[0],
							Technical: descs[1],
							Usecase:   descs[2],
						}

						if err := s.mysqlRepo.UpdateBookDescription(book.ID, bookDesc); err != nil {
							log.Printf("[Worker %d] ⚠️  Failed to update MySQL for book %d: %v\n", workerID, book.ID, err)
							continue
						}

						// Ingest to Qdrant
						if err := s.ingestToQdrant(ctx, book.ID, descs); err != nil {
							log.Printf("[Worker %d] ⚠️  Failed to ingest to Qdrant for book %d: %v\n", workerID, book.ID, err)
							continue
						}

						batchProcessed++
					}
				}

				processedMutex.Lock()
				totalProcessed += batchProcessed
				processedMutex.Unlock()

				log.Printf("[Worker %d] ✅ Completed %d books\n", workerID, batchProcessed)
			}
		}(w)
	}

	// Send batches to workers
	go func() {
		for _, batch := range batches {
			batchChan <- batch
		}
		close(batchChan)
	}()

	// Wait for all workers to finish
	wg.Wait()

	log.Printf("\n✅ Parallel batch ingestion complete. Processed %d/%d books successfully\n", totalProcessed, len(books))
	return nil
}

// ingestToQdrant handles embedding generation and Qdrant insertion
// (Same implementation as in ingest.go)
func (s *BatchIngestionService) ingestToQdrant(ctx context.Context, bookID uint, descriptions []string) error {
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
		pointID := uint64(time.Now().UnixNano()) + uint64(i)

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
func (s *BatchIngestionService) retryWithBackoff(ctx context.Context, fn func() error) error {
	maxRetries := 3
	baseDelay := 10 // seconds

	if v := os.Getenv("LLM_MAX_RETRIES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			maxRetries = n
		}
	}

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

		if attempt == maxRetries {
			break
		}

		wait := baseDelay * (1 << uint(attempt))
		if wait > 300 {
			wait = 300
		}

		log.Printf("⚠️  Retry attempt %d/%d after %d seconds\n", attempt+1, maxRetries, wait)
		time.Sleep(time.Duration(wait) * time.Second)
	}
	return lastErr
}
