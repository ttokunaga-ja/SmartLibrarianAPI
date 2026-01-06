package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"book-rag-agent/internal/handler"
	"book-rag-agent/internal/llm"
	"book-rag-agent/internal/repository/mysql"
	"book-rag-agent/internal/repository/vector"
	"book-rag-agent/internal/service/rag"
	"book-rag-agent/internal/service/search"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Printf("⚠️  Warning: Could not load .env file: %v", err)
	}

	ctx := context.Background()

	// Load configuration
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		log.Fatal("❌ GEMINI_API_KEY not set")
	}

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

	qdrantHost := os.Getenv("QDRANT_HOST")
	if qdrantHost == "" {
		qdrantHost = "localhost"
	}

	serverPort := os.Getenv("SERVER_PORT")
	if serverPort == "" {
		serverPort = "8080"
	}

	// Build MySQL DSN
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbUser, dbPassword, dbHost, dbPort, dbName)

	log.Println("🚀 Initializing Book Recommendation RAG System...")

	// Initialize MySQL
	log.Println("📚 Connecting to MySQL...")
	mysqlRepo, err := mysql.NewMySQLClient(dsn)
	if err != nil {
		log.Fatalf("❌ Failed to initialize MySQL: %v", err)
	}
	defer mysqlRepo.Close()
	log.Println("✅ MySQL connected")

	// Initialize Qdrant
	log.Println("🔍 Connecting to Qdrant...")
	qdrantRepo, err := vector.NewQdrantClient(qdrantHost)
	if err != nil {
		log.Fatalf("❌ Failed to initialize Qdrant: %v", err)
	}
	log.Println("✅ Qdrant connected")

	// Initialize Gemini
	log.Println("🤖 Initializing Gemini client...")
	useMock := os.Getenv("USE_MOCK_LLM") == "true"
	var geminiClient *llm.Client
	if useMock {
		var err error
		geminiClient, err = llm.NewMockClient(ctx)
		if err != nil {
			log.Fatalf("❌ Failed to initialize mock Gemini: %v", err)
		}
		log.Println("✅ Using MOCK Gemini client")
	} else {
		geminiClient, err = llm.NewGenAIClient(ctx, apiKey)
		if err != nil {
			log.Fatalf("❌ Failed to initialize Gemini: %v", err)
		}
		log.Println("✅ Gemini initialized")
	}
	defer geminiClient.Close()

	// Initialize Search Service
	log.Println("🔎 Initializing Search Service...")
	analyzer := search.NewAnalyzer(geminiClient)
	retriever := search.NewRetriever(qdrantRepo, mysqlRepo, geminiClient)
	log.Println("✅ Search Service ready")

	// Initialize RAG Service
	log.Println("📖 Initializing RAG Service...")
	responder := rag.NewResponder(geminiClient)
	log.Println("✅ RAG Service ready")

	// Initialize HTTP Handler
	log.Println("🌐 Initializing HTTP Handler...")
	recommendHandler := handler.NewRecommendHandler(analyzer, retriever, responder)
	log.Println("✅ HTTP Handler ready")

	// Setup Echo router
	e := echo.New()

	// Middleware
	e.Use(middleware.Logger())
	e.Use(middleware.Recover())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Content-Type", "Authorization"},
	}))

	// Health check endpoint
	e.GET("/health", func(c echo.Context) error {
		return c.JSON(200, map[string]string{
			"status":  "ok",
			"service": "book-recommendation-rag",
		})
	})

	// Recommendation API endpoint
	e.POST("/api/v1/recommend", recommendHandler.Handle)

	// Startup message
	fmt.Println("\n" + "================================================")
	fmt.Println("🎉 Book Recommendation RAG System Started!")
	fmt.Println("================================================")
	fmt.Printf("📡 Server Port: %s\n", serverPort)
	fmt.Printf("📚 MySQL: %s:%s/%s\n", dbHost, dbPort, dbName)
	fmt.Printf("🔍 Qdrant: %s:6333\n", qdrantHost)
	modelName := os.Getenv("GEMINI_MODEL_NAME")
	if modelName == "" {
		modelName = "models/gemini-3-flash"
	}
	fmt.Printf("🤖 Model: %s\n", modelName)
	fmt.Println("================================================")
	fmt.Println("\n📝 API Endpoints:")
	fmt.Println("  GET  /health              - Health check")
	fmt.Println("  POST /api/v1/recommend    - Get book recommendations")
	fmt.Println("\n📖 Example request:")
	fmt.Println(`  curl -X POST http://localhost:` + serverPort + `/api/v1/recommend \`)
	fmt.Println(`    -H "Content-Type: application/json" \`)
	fmt.Println(`    -d '{"query": "JavaScript programming books"}'`)
	fmt.Println("\n" + "================================================")

	// Start server
	log.Printf("🌐 Starting server on port %s...\n", serverPort)
	if err := e.Start(":" + serverPort); err != nil {
		log.Fatalf("❌ Server failed: %v", err)
	}
}
