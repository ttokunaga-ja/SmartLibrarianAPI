package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/loader"
	"book-rag-agent/internal/repository/mysql"
	"book-rag-agent/internal/repository/vector"
	"book-rag-agent/internal/service"

	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables from .env file
	// Note: godotenv.Load() doesn't override existing environment variables
	// We need to manually override with values from .env if present
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Could not load .env file: %v\n", err)
	}

	// Force override GEMINI_API_KEY from .env file if it exists
	// This ensures we use the key from .env, not any pre-existing environment variable
	envFile := ".env"
	envVars, err := godotenv.Read(envFile)
	if err == nil {
		if apiKey, exists := envVars["GEMINI_API_KEY"]; exists && apiKey != "" {
			os.Setenv("GEMINI_API_KEY", apiKey)
			fmt.Printf("[DEBUG] .env GEMINI_API_KEY loaded and set: length=%d\n", len(apiKey))
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
	defer cancel()

	// Initialize MySQL client
	fmt.Println("🚀 =================================================")
	fmt.Println("   BOOK RECOMMENDATION RAG - DATA INGESTION")
	fmt.Println("   ================================================")

	fmt.Println("\n📚 Initializing MySQL Client...")
	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" {
		dbHost = "localhost"
	}
	dbUser := os.Getenv("DB_USER")
	if dbUser == "" {
		dbUser = "bookuser"
	}
	dbPassword := os.Getenv("DB_PASSWORD")
	if dbPassword == "" {
		dbPassword = "bookpass"
	}
	dbName := os.Getenv("DB_NAME")
	if dbName == "" {
		dbName = "book_db"
	}
	dbPort := os.Getenv("DB_PORT")
	if dbPort == "" {
		dbPort = "3306"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbUser, dbPassword, dbHost, dbPort, dbName)

	mysqlClient, err := mysql.NewMySQLClient(dsn)
	if err != nil {
		log.Fatalf("Failed to initialize MySQL client: %v", err)
	}
	defer mysqlClient.Close()
	fmt.Println("✅ MySQL client initialized")

	// Initialize Qdrant client
	fmt.Println("\n🔍 Initializing Qdrant Client...")
	qdrantHost := os.Getenv("QDRANT_HOST")
	if qdrantHost == "" {
		qdrantHost = "localhost"
	}

	qdrantClient, err := vector.NewQdrantClient(qdrantHost)
	if err != nil {
		log.Fatalf("Failed to initialize Qdrant client: %v", err)
	}
	defer qdrantClient.Close()
	fmt.Println("✅ Qdrant client initialized")

	// Initialize Gemini client
	fmt.Println("\n🤖 Initializing Gemini Client...")
	useMock := os.Getenv("USE_MOCK_LLM") == "true"
	var geminiClient *llm.Client
	if useMock {
		var err error
		geminiClient, err = llm.NewMockClient(ctx)
		if err != nil {
			log.Fatalf("Failed to initialize mock Gemini client: %v", err)
		}
		fmt.Println("✅ Using MOCK Gemini client for ingestion")
	} else {
		apiKey := os.Getenv("GEMINI_API_KEY")
		if apiKey == "" {
			log.Fatalf("GEMINI_API_KEY is not set. Please set it in .env file")
		}

		// Trim whitespace from API key (in case of trailing newlines or spaces)
		apiKey = strings.TrimSpace(apiKey)

		// DEBUG: Verify API key details
		fmt.Printf("[DEBUG] API Key Details:\n")
		fmt.Printf("  Length: %d chars\n", len(apiKey))
		fmt.Printf("  First 10 chars: %s...\n", apiKey[:10])
		fmt.Printf("  Last 10 chars: ...%s\n", apiKey[len(apiKey)-10:])
		fmt.Printf("  Starts with 'AIza': %v\n", len(apiKey) > 4 && apiKey[:4] == "AIza")

		var err error
		geminiClient, err = llm.NewGenAIClient(ctx, apiKey)
		if err != nil {
			log.Fatalf("Failed to initialize Gemini client: %v", err)
		}
		fmt.Println("✅ Gemini client initialized")
	}
	defer geminiClient.Close()

	// Step 1: Load CSV data
	fmt.Println("\n📖 Loading CSV data...")
	csvPath := "data/BookList.csv"
	books, err := loader.LoadBooksFromCSV(csvPath)
	if err != nil {
		log.Fatalf("Failed to load CSV: %v", err)
	}

	// Step 2: Insert books into MySQL
	fmt.Println("\n💾 Inserting books into MySQL...")
	if err := loader.InsertBooksIntoMySQL(mysqlClient, books); err != nil {
		log.Fatalf("Failed to insert books: %v", err)
	}

	// Step 3: Run ingestion service (generate descriptions, embeddings, upsert to Qdrant)
	fmt.Println("\n⚙️  Starting Ingestion Pipeline...")
	fmt.Println("   - Generating descriptions via Gemini")
	fmt.Println("   - Creating embeddings (768-dim vectors)")
	fmt.Println("   - Upserting to Qdrant")
	fmt.Println("")

	// Read optional sample size from environment (INGEST_SAMPLE_SIZE). If <=0, process all pending books.
	ingestSample := os.Getenv("INGEST_SAMPLE_SIZE")
	limit := 0
	if ingestSample != "" {
		if v, err := strconv.Atoi(ingestSample); err == nil && v > 0 {
			limit = v
		}
	}

	// Check if batch processing is enabled
	batchEnabled := os.Getenv("BATCH_ENABLED") == "true"
	parallelEnabled := os.Getenv("PARALLEL_BATCH_ENABLED") == "true"

	ingestionService := service.NewIngestionService(mysqlClient, qdrantClient, geminiClient)

	if parallelEnabled {
		// Use parallel worker pool processing
		fmt.Println("🔄 Using parallel worker pool for processing")
		if err := ingestionService.RunParallelIngestion(ctx, limit); err != nil {
			log.Fatalf("Parallel ingestion failed: %v", err)
		}
	} else if batchEnabled {
		// Use Batch API processing
		fmt.Println("📦 Using Batch API for processing (note: Batch API may not be available)")
		batchIngestionService := service.NewBatchIngestionService(mysqlClient, qdrantClient, geminiClient)
		if err := batchIngestionService.RunBatchIngestion(ctx, limit); err != nil {
			log.Fatalf("Batch ingestion failed: %v", err)
		}
	} else {
		// Use sequential processing (default, most reliable)
		fmt.Println("📝 Using sequential processing (reliable, slower)")
		if err := ingestionService.RunIngestion(ctx, limit); err != nil {
			log.Fatalf("Ingestion failed: %v", err)
		}
	}

	// Step 4: Verify results
	fmt.Println("\n📊 Verifying ingestion results...")
	bookCount, err := loader.GetBookCount(mysqlClient)
	if err != nil {
		log.Fatalf("Failed to get book count: %v", err)
	}
	fmt.Printf("   ✅ Books in MySQL: %d\n", bookCount)

	fmt.Println("=================================================")
	fmt.Println("✅ Ingestion pipeline completed successfully!")
	fmt.Println("=================================================")
	fmt.Println("Summary:")
	fmt.Printf("  📚 Total books loaded: %d\n", bookCount)
	fmt.Println("  🔍 Vector database: Qdrant (books_knowledge collection)")
	fmt.Println("  💬 API Server: Ready on http://localhost:8080")
	fmt.Println("Next: Start the API server with:")
	fmt.Println("  go run cmd/server/main.go")
	fmt.Println("=================================================")
}
