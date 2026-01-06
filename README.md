# Book Recommendation RAG System

A production-grade AI-powered book recommendation system built with Go, Gemini AI, Qdrant vector database, and MySQL. This system implements semantic search with LLM-driven natural language recommendations.

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────┐
│                    HTTP API Server (Echo)                     │
│                   /api/v1/recommend                           │
└─────────────────┬───────────────────────────────────────────┘
                  │
        ┌─────────▼──────────┐
        │  HTTP Handler      │
        │  (recommend.go)    │
        └─────────┬──────────┘
                  │
        ┌─────────▼──────────────────┐
        │  Search Service            │
        ├────────────────────────────┤
        │ • Analyzer                 │ → Extracts keywords, filters
        │ • Retriever                │ → Vector search + aggregation
        └─────────┬──────────────────┘
                  │
        ┌─────────▼──────────────────┐
        │  RAG Service               │
        ├────────────────────────────┤
        │ • Responder                │ → LLM-based recommendations
        └─────────┬──────────────────┘
                  │
        ┌─────────▼──────────────────┐
        │  Repository Layer          │
        ├────────────────────────────┤
        │ • MySQL (books metadata)   │
        │ • Qdrant (vector search)   │
        │ • Gemini (embeddings)      │
        └────────────────────────────┘
```

## Features

✨ **Intelligent Search**
- LLM-powered query analysis to extract keywords and filters
- Semantic vector search with Qdrant (768-dim embeddings)
- Multi-aspect matching (summary, technical, usecase)

🎯 **Smart Recommendations**
- Hybrid retrieval combining vector similarity + SQL metadata
- Natural language explanation generation using Gemini
- Price filtering and book aggregation

📚 **Data Management**
- LLM-driven semantic chunking into 3 meaningful aspects
- Automatic embedding generation and indexing
- Full-text search with vector embeddings

## Project Structure

```
.
├── cmd/
│   ├── ingest/main.go          # Data ingestion CLI
│   └── server/main.go          # HTTP API server
├── internal/
│   ├── handler/
│   │   └── recommend.go         # HTTP endpoint handler
│   ├── llm/
│   │   ├── client.go            # Gemini API client (official SDK)
│   │   └── generator.go         # Book description generation
│   ├── repository/
│   │   ├── mysql/
│   │   │   └── client.go        # MySQL client with GORM
│   │   └── vector/
│   │       └── client.go        # Qdrant HTTP client
│   └── service/
│       ├── ingest.go            # Data ingestion pipeline
│       ├── search/
│       │   ├── analyzer.go      # Query analysis
│       │   └── retriever.go     # Vector search + aggregation
│       └── rag/
│           └── responder.go     # Recommendation generation
├── scripts/
│   ├── init.sql                 # Database schema + seed data
│   └── docker-compose.yml       # Infrastructure setup
├── data/
│   └── BookList.csv            # Book catalog data
├── go.mod                       # Go module definition
└── .env                         # Environment configuration
```

## Tech Stack

- **Language**: Go 1.25+
- **LLM**: Google Gemini series. Recommended SRLA defaults:
  - **Ingestion/Research**: `models/deep-research-pro-preview-12-2025` (Deep Research for structured description generation)
  - **Realtime/Inference**: `models/gemini-3-flash-preview` (Flash for low-latency recommendation responses)
  See `docs/SRLA_PROMPTS_AND_API.md` for system prompt templates and API request examples.
- **Vector DB**: Qdrant (768-dimensional Cosine distance)
- **Database**: MySQL 8.0 with JSON support
- **HTTP Framework**: Echo v4
- **ORM**: GORM with MySQL driver

## Setup Instructions

### 1. Prerequisites

```bash
# Ensure you have:
# - Go 1.25 or later
# - Docker and Docker Compose
# - Gemini API key (get from https://makersuite.google.com/app/apikeys)
```

### 2. Environment Setup

```bash
# Clone/navigate to project directory
cd /mnt/c/Users/TAKUMI/AndroidStudioProjects/saProgrammingExercisesAPI

# Create .env file
cat > .env <<EOF
# Database Configuration
DB_HOST=localhost
DB_PORT=3306
DB_USER=bookuser
DB_PASSWORD=bookpass
DB_NAME=book_db

# Vector Database
QDRANT_HOST=localhost

# LLM Configuration
GEMINI_API_KEY=your_api_key_here

# Server Configuration
SERVER_PORT=8080
EOF
```

### 3. Infrastructure Setup

```bash
# Start MySQL and Qdrant services
docker-compose -f scripts/docker-compose.yml up -d

# Wait for services to be ready (30 seconds)
sleep 30

# Verify services
curl http://localhost:6333/health  # Qdrant health check
```

### 4. Build Binaries

```bash
# Download dependencies
go mod download

# Build ingest CLI
go build -o ingest ./cmd/ingest

# Build server
go build -o server ./cmd/server
```

### 5. Data Ingestion

```bash
# Run the ingestion pipeline
./ingest

# Expected output:
# 🚀 Initializing Ingestion Service...
# 📚 Fetching books from MySQL...
# 🤖 Generating descriptions with Gemini...
# 🔍 Embedding descriptions...
# 💾 Upserting to Qdrant...
# ✅ Ingestion completed!
```

### 6. Start API Server

```bash
# Run the HTTP server
./server

# Server will start on http://localhost:8080
# Expected output:
# 🎉 Book Recommendation RAG System Started!
# 📡 Server Port: 8080
# 📚 MySQL: localhost:3306/book_db
# 🔍 Qdrant: localhost:6333
# 🤖 Model: models/gemini-3-flash
```

## API Reference

### Health Check

```bash
curl -X GET http://localhost:8080/health
```

Response:
```json
{
  "status": "ok",
  "service": "book-recommendation-rag"
}
```

### Get Book Recommendations

```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{
    "query": "JavaScript programming books under 5000 yen"
  }'
```

Request Schema:
```json
{
  "query": "string (required) - Natural language query"
}
```

Response Schema:
```json
{
  "status": "success",
  "query": "JavaScript programming books under 5000 yen",
  "count": 2,
  "recommendations": [
    {
      "rank": 1,
      "book_id": 9,
      "title": "Javaの絵本",
      "author": "Nana Yamaguchi",
      "price": 2800,
      "isbn": "978-4295999249",
      "matched_aspect": "technical",
      "relevance_score": 0.8234,
      "reason": "This book is perfect for learning JavaScript fundamentals with clear visual examples and practical code."
    }
  ]
}
```

## Search Pipeline

### Phase 1: Query Analysis (Analyzer)
```
User Query → LLM Analysis → {keywords: [...], max_price: ...}
```

The Analyzer uses Gemini to extract:
- **Keywords**: Core topics for semantic search
- **Max Price**: Budget filter from natural language

### Phase 2: Vector Search (Retriever)
```
Keywords → Embedding → Qdrant Search → Aggregation → MySQL Lookup
```

The Retriever:
1. Embeds the query using gemini-embedding-001
2. Searches similar vectors in Qdrant (threshold: 0.3)
3. Aggregates results by book_id (takes max score)
4. Applies price filter
5. Fetches full book details from MySQL

### Phase 3: Recommendation Generation (Responder)
```
Top Results → LLM Context → Gemini JSON → Structured Recommendations
```

The Responder:
1. Builds context from top K results
2. Uses Gemini to generate personalized explanations
3. Returns structured JSON with reasons

## Data Schema

### MySQL Database
```sql
CREATE TABLE books (
  id BIGINT PRIMARY KEY,
  title VARCHAR(255),
  author VARCHAR(255),
  publisher VARCHAR(255),
  price INT,
  isbn VARCHAR(20) UNIQUE,
  description_summary TEXT,  -- Generated Summary (overview)
  description_technical TEXT, -- Generated Technical details
  description_usecase TEXT,   -- Generated Use-case / benefits
  created_at TIMESTAMP,
  updated_at TIMESTAMP
);
```

### Qdrant Vector Store
```
Collection: books_knowledge
- Dimensions: 768
- Distance: Cosine similarity
- Payload:
  {
    "book_id": uint,
    "chunk_type": "summary|technical|usecase",
    "content_text": string,
    "price": int
  }
```

## Performance Characteristics

- **Embedding Generation**: ~200ms per book (Gemini gemini-embedding-001)
- **Vector Search**: ~50ms for top 50 results (Qdrant)
- **Description Generation**: ~2-3s per book (Gemini 1.5 Pro)
- **Recommendation Generation**: ~1-2s per query (Gemini 1.5 Pro)
- **Total API Response**: ~2-3 seconds (end-to-end)

## Example Queries

```bash
# Example 1: Find programming books
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "programming books for beginners"}'

# Example 2: Find JavaScript books with budget constraint
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "JavaScript books under 3000 yen"}'

# Example 3: Find Java books
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "Java programming with visual examples"}'
```

## Troubleshooting

### Qdrant Connection Failed
```
Error: failed to connect to Qdrant: connection refused
Solution: Ensure docker-compose services are running
$ docker-compose -f scripts/docker-compose.yml ps
```

### Gemini API Error
```
Error: API key is invalid or expired
Solution: Verify GEMINI_API_KEY in .env file
$ echo $GEMINI_API_KEY
```

### MySQL Connection Failed
```
Error: access denied for user 'bookuser'@'localhost'
Solution: Check DB credentials in .env
$ docker exec mysql_container mysql -u bookuser -p
```

### No Results Found
```
Response: {"status": "success", "recommendations": []}
Solution: 
1. Verify data was ingested: SELECT COUNT(*) FROM books;
2. Check Qdrant points: curl http://localhost:6333/collections/books_knowledge
3. Check vector dimensions: vector size should be 768
```

## Development Commands

```bash
# Format code
go fmt ./...

# Run linter (if golangci-lint installed)
golangci-lint run ./...

# Build all binaries
go build -o ingest ./cmd/ingest
go build -o server ./cmd/server

# View logs from Docker services
docker-compose -f scripts/docker-compose.yml logs -f mysql
docker-compose -f scripts/docker-compose.yml logs -f qdrant

# Stop services
docker-compose -f scripts/docker-compose.yml down
```

## Testing the Full Pipeline

```bash
#!/bin/bash

# 1. Start infrastructure
docker-compose -f scripts/docker-compose.yml up -d
sleep 30

# 2. Ingest data
./ingest

# 3. Start server in background
./server &
SERVER_PID=$!
sleep 5

# 4. Test API
echo "Testing API..."
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "JavaScript books"}'

# 5. Cleanup
kill $SERVER_PID
docker-compose -f scripts/docker-compose.yml down
```

## Future Enhancements

- [ ] Batch recommendation generation
- [ ] User feedback integration for ranking
- [ ] Advanced filtering (genre, publication date)
- [ ] Multi-language support
- [ ] Recommendation explanations in native language
- [ ] Book similarity recommendations
- [ ] Personalized rankings based on user history

## License

MIT

## Author

Developed as a comprehensive exercise in building production-grade RAG systems with Go, LLMs, and vector databases.
