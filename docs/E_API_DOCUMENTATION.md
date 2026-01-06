# 📖 Book Recommendation RAG API Documentation

## Base URL
```
http://localhost:8080
```

## Endpoints

### 1. Health Check

**Endpoint**: `GET /health`

**Description**: Check API server health status

**Response** (200 OK):
```json
{
  "status": "ok",
  "service": "book-recommendation-rag"
}
```

---

### 2. Get Book Recommendations

**Endpoint**: `POST /api/v1/recommend`

**Description**: Query the RAG system and get personalized book recommendations

**Request**:
```json
{
  "query": "I want to learn JavaScript programming basics"
}
```

**Request Parameters**:
| Field | Type | Required | Description |
|-------|------|----------|-------------|
| query | string | Yes | Natural language search query |

**Response** (200 OK - Success):
```json
{
  "status": "success",
  "query": "I want to learn JavaScript programming basics",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 6,
      "title": "初めてのJavaScript",
      "author": "John Doe",
      "price": 2500,
      "isbn": "978-1234567890",
      "matched_aspect": "overview",
      "relevance_score": 0.8732,
      "reason": "This book is a comprehensive guide to JavaScript fundamentals with practical examples, perfectly suited for beginners wanting to master the basics."
    },
    {
      "rank": 2,
      "book_id": 9,
      "title": "Javaの絵本",
      "author": "Jane Smith",
      "price": 3200,
      "isbn": "978-0987654321",
      "matched_aspect": "technology",
      "relevance_score": 0.7654,
      "reason": "While focused on Java, this book shares similar OOP concepts and patterns that will deepen your programming understanding."
    }
  ],
  "count": 2
}
```

**Response** (200 OK - No Results):
```json
{
  "status": "success",
  "query": "obscure book topic",
  "recommendations": [],
  "count": 0
}
```

**Response** (400 Bad Request):
```json
{
  "status": "error",
  "error": "query cannot be empty"
}
```

**Response** (400 Bad Request - Invalid JSON):
```json
{
  "status": "error",
  "error": "invalid request: unexpected EOF"
}
```

**Response** (500 Internal Server Error):
```json
{
  "status": "error",
  "query": "JavaScript programming",
  "error": "query analysis failed: context deadline exceeded"
}
```

---

## Response Fields

### RecommendResponse

| Field | Type | Description |
|-------|------|-------------|
| status | string | "success" or "error" |
| query | string | Echo of the user's query |
| recommendations | array | Array of Recommendation objects |
| count | integer | Number of recommendations returned |
| error | string | Error message (only if status is "error") |

### Recommendation Object

| Field | Type | Description |
|-------|------|-------------|
| rank | integer | Ranking position (1-indexed) |
| book_id | integer | Database book ID |
| title | string | Book title |
| author | string | Author name |
| price | integer | Book price in ¥ (Japanese Yen) |
| isbn | string | ISBN identifier |
| matched_aspect | string | "overview", "technology", or "usecase" |
| relevance_score | float | Cosine similarity score (0.0-1.0) |
| reason | string | AI-generated explanation for recommendation |

---

## Error Codes

| HTTP Status | Error Type | Description |
|-------------|-----------|-------------|
| 200 | N/A | Request successful (check `status` field for result) |
| 400 | Bad Request | Invalid JSON or missing required fields |
| 500 | Internal Server Error | Query analysis, search, or generation failed |

---

## Example cURL Commands

### Basic Query
```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "JavaScript books for beginners"}'
```

### Advanced Query (with implied price filter)
```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "affordable Go programming books under 3000 yen"}'
```

### Health Check
```bash
curl http://localhost:8080/health
```

---

## Backend Processing Pipeline

```
1. Query Received
   ↓
2. Query Analyzer
   - Extracts keywords (via Gemini)
   - Extracts price filter (if specified)
   ↓
3. Query Embedding
   - Convert keywords to 768-dim vector
   ↓
4. Vector Search
   - Search Qdrant for similar content
   - Apply price filter (if present)
   ↓
5. Result Aggregation
   - Group matches by book_id
   - Keep highest relevance score per book
   ↓
6. MySQL Enrichment
   - Fetch book metadata (title, author, price, ISBN)
   ↓
7. Recommendation Generation
   - Generate personalized reasons (via Gemini)
   - Format JSON response
   ↓
8. Response Returned
```

---

## Performance Characteristics

| Operation | Typical Time |
|-----------|-------------|
| Query parsing & validation | < 10ms |
| Query analysis (Gemini) | 1-3 seconds |
| Vector embedding | 500-800ms |
| Vector search (Qdrant) | 50-200ms |
| MySQL data fetch | 20-100ms |
| Recommendation generation (Gemini) | 1-2 seconds |
| **Total latency** | **3-7 seconds** |

**Note**: First request may be slower due to connection establishment. Subsequent requests benefit from connection pooling.

---

## Data Models

### Query Analysis (Internal)
```go
type QueryAnalysis struct {
  Keywords []string
  MaxPrice *int  // nil if not specified
}
```

### Search Result (Internal)
```go
type SearchResult struct {
  BookID           uint
  Title            string
  Author           string
  Price            int
  ISBN             string
  MatchedChunkType string  // "summary", "technical", "usecase"
  MatchedContent   string
  RelevanceScore   float32
}
```

---

## Sample Workflow

### Step 1: Start Server
```bash
$ go run cmd/server/main.go
🚀 Initializing Book Recommendation RAG System...
📚 Connecting to MySQL...
✅ MySQL connected
🔍 Connecting to Qdrant...
✅ Qdrant connected
🤖 Initializing Gemini client...
✅ Gemini initialized
🔎 Initializing Search Service...
✅ Search Service ready
📖 Initializing RAG Service...
✅ RAG Service ready
🌐 Initializing HTTP Handler...
✅ HTTP Handler ready

================================================
🎉 Book Recommendation RAG System Started!
================================================
📡 Server Port: 8080
📚 MySQL: localhost:3306/book_db
🔍 Qdrant: localhost:6333
🤖 Model: models/gemini-3-flash
================================================

📝 API Endpoints:
  GET  /health              - Health check
  POST /api/v1/recommend    - Get book recommendations

📖 Example request:
  curl -X POST http://localhost:8080/api/v1/recommend \
    -H "Content-Type: application/json" \
    -d '{"query": "JavaScript programming books"}'

================================================
```

### Step 2: Make Request
```bash
$ curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "JavaScript books for beginners"}'
```

### Step 3: Receive Response
```json
{
  "status": "success",
  "query": "JavaScript books for beginners",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 6,
      "title": "初めてのJavaScript",
      "author": "John Doe",
      "price": 2500,
      "isbn": "978-1234567890",
      "matched_aspect": "overview",
      "relevance_score": 0.8732,
      "reason": "Perfect for beginners, this book covers JavaScript fundamentals with clear examples and practical exercises."
    }
  ],
  "count": 1
}
```

---

## Rate Limiting & Quotas

Currently **no rate limiting** implemented. For production deployment, add:
- Per-IP rate limiting (e.g., 100 req/min)
- API key authentication
- Usage quota tracking
- DDoS protection

---

## Authentication (Future Extension)

Current implementation uses **no authentication**. To add JWT:

```go
e.Use(middleware.JWTWithConfig(middleware.JWTConfig{
  SigningKey: []byte("secret"),
}))
```

---

## CORS Configuration

Currently allows all origins:
```go
middleware.CORSWithConfig(middleware.CORSConfig{
  AllowOrigins: []string{"*"},
  AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
  AllowHeaders: []string{"Content-Type", "Authorization"},
})
```

For production, restrict to specific domains:
```go
AllowOrigins: []string{"https://yourdomain.com"},
```

---

## Troubleshooting

### Query Returns No Results
1. Check if data was ingested: `go run cmd/ingest/main.go`
2. Verify Qdrant has vectors: `curl http://localhost:6333/collections`
3. Try simpler query (fewer keywords)

### Slow Responses
1. Check Gemini API latency (network issue?)
2. Verify MySQL connection pool: `docker-compose logs mysql`
3. Check Qdrant memory: `curl http://localhost:6333/collections/books_knowledge`

### API Server Won't Start
1. Verify MySQL is running: `docker-compose ps`
2. Check Qdrant is accessible: `curl http://localhost:6333/health`
3. Verify GEMINI_API_KEY is set: `echo $GEMINI_API_KEY`

---

## Changelog

### v1.0.0 (January 6, 2026)
- Initial release
- 4-phase implementation complete
- Production-ready RAG system
- Full API documentation

---

**API Version**: 1.0.0  
**Last Updated**: January 6, 2026
