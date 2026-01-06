# 🚀 Quick Start: End-to-End Testing with Real Data

This guide walks you through the complete E2E testing of the Book Recommendation RAG system with 348 real books from `data/BookList.csv`.

---

## ⚡ Prerequisites

**Required**:
- ✅ Docker and Docker Compose installed
- ✅ Go 1.21+ installed
- ✅ GEMINI_API_KEY set in `.env` file
- ✅ CSV data at `data/BookList.csv` (348 books)

### Run a small SRLA test (5 books)
To validate Deep Research (SRLA) description generation on a small sample (no mock):

```bash
# Ensure GEMINI_API_KEY is set in .env or env
export USE_MOCK_LLM=false
export GEMINI_DESC_MODEL_NAME=models/deep-research-pro-preview-12-2025
# Ingest only 5 pending books for testing:
export INGEST_SAMPLE_SIZE=5
go run cmd/ingest/main.go
```

After the run, verify MySQL description columns and Qdrant collection for ingested books.

**Verify Setup**:
```bash
docker-compose --version    # Docker Compose running
go version                  # Go 1.21+
cat .env | grep GEMINI      # API key configured
ls -la data/BookList.csv    # CSV file exists (349 lines)
```

---

## 📋 Complete E2E Testing Workflow

### Phase 1: Start Infrastructure (2-3 minutes)

```bash
# Navigate to project root
cd /mnt/c/Users/TAKUMI/AndroidStudioProjects/saProgrammingExercisesAPI

# Start MySQL and Qdrant containers
docker-compose up -d

# Wait for health checks
sleep 10

# Verify services are running
docker-compose ps
```

**Expected Output**:
```
NAME                COMMAND                  STATE
book-rag-mysql      "docker-entrypoint..."   Up (healthy)
book-rag-qdrant     "/qdrant"               Up (healthy)
```

---

### Phase 2: Build Binaries (30 seconds)

```bash
# Build ingestion CLI
go build -o /tmp/ingest ./cmd/ingest

# Build API server
go build -o /tmp/server ./cmd/server

# Verify both build successfully
ls -lh /tmp/ingest /tmp/server
```

**Expected Output**:
```
✅ ingest binary: ~26MB
✅ server binary: ~25MB
```

---

### Phase 3: Real Data Ingestion (20-30 minutes)

This step loads 348 real books from CSV, generates LLM descriptions, creates vector embeddings, and stores them in Qdrant.

```bash
# Run the ingestion pipeline
DB_HOST=127.0.0.1 QDRANT_HOST=127.0.0.1 /tmp/ingest
```

**What Happens**:
1. 📖 Loads CSV file (348 books)
2. 💾 Inserts books into MySQL with duplicate detection
3. 🤖 Generates descriptions for each book via Gemini API
   - Creates 3 text variants: overview, technical, benefits
   - Rate limited at 2 seconds between API calls
4. 📊 Generates vector embeddings (768-dimensional)
5. 🔍 Upsets vectors to Qdrant collection
6. ✅ Verifies counts match

**Expected Console Output** (abbreviated):
```
🚀 =================================================
   BOOK RECOMMENDATION RAG - DATA INGESTION
   ================================================

📚 Initializing MySQL Client...
✅ MySQL client initialized

🔍 Initializing Qdrant Client...
✅ Qdrant client initialized

🤖 Initializing Gemini Client...
✅ Gemini client initialized

📖 Loading CSV data...
✅ Successfully loaded 348 books from CSV

💾 Inserting books into MySQL...
✓ Inserted book 2: ゲーム開発のための物理シミュレーション入門
✓ Inserted book 3: The Java 3D API仕様
...
⏭️  Skipping book 6 (already exists): 初めてのJavaScript
⏭️  Skipping book 9 (already exists): Javaの絵本 増補改訂版
...

⚙️  Starting Ingestion Pipeline...
   - Generating descriptions via Gemini
   - Creating embeddings (768-dim vectors)
   - Upserting to Qdrant

[i/346] Processing book 1: ゲーム開発のための...
[2/346] Processing book 2: The Java 3D API仕様
...
[346/346] Processing book 346: ソーシャルコンピューティング入門

📊 Verifying ingestion results...
   ✅ Books in MySQL: 348

=================================================
✅ Ingestion pipeline completed successfully!
=================================================

Summary:
  📚 Total books loaded: 348
  🔍 Vector database: Qdrant (books_knowledge collection)
  💬 API Server: Ready on http://localhost:8080

Next: Start the API server with:
  go run cmd/server/main.go
=================================================
```

**⏱️ Typical Timeline**:
- CSV Load: ~1 second
- MySQL Insert: ~5 seconds
- Description Generation: ~12 minutes (348 × 2sec rate limit + Gemini API time)
- Embedding Generation: ~5 minutes
- Qdrant Upsert: ~2 minutes
- **Total**: ~20-30 minutes

**Monitor Progress**:
```bash
# In another terminal, watch MySQL records
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db \
  -e "SELECT COUNT(*) as total_books FROM books;"

# Watch Qdrant vector count
curl -s http://127.0.0.1:6333/collections/books_knowledge \
  | jq '.result.points_count'
```

---

### Phase 4: Start API Server (10 seconds)

```bash
# Run in a new terminal
DB_HOST=127.0.0.1 QDRANT_HOST=127.0.0.1 /tmp/server
```

**Expected Output**:
```
🚀 Starting Book Recommendation API Server...
📚 Loading environment configuration...
🔧 Initializing services...
✅ Database connection: OK
✅ Vector store connection: OK
✅ LLM client: OK
🌐 HTTP Server listening on :8080
```

**Verify Server Health**:
```bash
curl http://localhost:8080/health | jq .
```

Expected response:
```json
{
  "status": "ok",
  "service": "book-recommendation-api",
  "timestamp": "2026-01-06T12:34:56Z"
}
```

---

### Phase 5: Test API Endpoints (1-2 minutes)

#### Test 1: Simple Recommendation Query
```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "Java programming for beginners"}'
```

**Expected Response** (abbreviated):
```json
{
  "query": "Java programming for beginners",
  "recommendations": [
    {
      "bookId": 12,
      "title": "増補改訂版Java言語で学ぶデザインパターン入門",
      "author": "結城 浩",
      "price": 3990,
      "relevanceScore": 0.95,
      "matchedAspect": "technical",
      "reason": "This book covers Java language fundamentals and design patterns..."
    },
    {
      "bookId": 15,
      "title": "Effective Java",
      "author": "Joshua Bloch",
      "price": 2730,
      "relevanceScore": 0.92,
      "matchedAspect": "overview",
      "reason": "Best practices for writing effective Java code..."
    },
    ...
  ]
}
```

#### Test 2: Price-Filtered Query
```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{
    "query": "web development books",
    "maxPrice": 3000,
    "limit": 5
  }'
```

**Expected**: Returns 5 recommendations for web development books under ¥3,000

#### Test 3: Category Search
```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "database design SQL"}'
```

**Expected**: Returns books on database and SQL topics

#### Test 4: Author-Based Query
```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "books by Joshua Bloch"}'
```

**Expected**: Returns books by that author (Effective Java)

---

## 🔍 Verification Checklist

After completing all phases, verify the system is working:

### ✅ Database Verification
```bash
# Check total book count
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db \
  -e "SELECT COUNT(*) as total FROM books;"
# Expected: 348

# Check descriptions are generated
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db \
  -e "SELECT COUNT(*) as with_descriptions FROM books WHERE description_summary IS NOT NULL OR description_technical IS NOT NULL OR description_usecase IS NOT NULL;"
# Expected: 348 (or 346 if 2 from seed data not regenerated)
```

### ✅ Vector Store Verification
```bash
# Check vector collection
curl -s http://127.0.0.1:6333/collections/books_knowledge | jq '.result | {name, points_count}'
# Expected: {"name": "books_knowledge", "points_count": 1044}  (348 × 3 aspects)

# List available collections
curl -s http://127.0.0.1:6333/collections | jq '.result.collections[] | {name}'
```

### ✅ API Server Verification
```bash
# Health check
curl http://localhost:8080/health

# Test recommendation
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "test"}' | jq '.recommendations | length'
# Expected: > 0 (should return multiple recommendations)
```

---

## 📊 Performance Metrics

| Component | Count | Status |
|-----------|-------|--------|
| Books from CSV | 348 | ✅ Loaded |
| Books in MySQL | 348 | ✅ Stored |
| Vector Embeddings | 1,044 | ✅ Generated (3 per book) |
| Qdrant Points | 1,044 | ✅ Indexed |
| API Endpoints | 3 | ✅ Functional |

---

## 🛑 Troubleshooting

### Issue: "Database connection failed"
```bash
# Verify MySQL is running
docker-compose ps | grep mysql

# Check MySQL logs
docker-compose logs mysql | tail -20

# Verify connectivity
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db -e "SELECT 1"
```

### Issue: "Qdrant connection failed"
```bash
# Verify Qdrant is running
docker-compose ps | grep qdrant

# Check health
curl http://127.0.0.1:6333/collections

# Restart if needed
docker-compose restart qdrant && sleep 5
```

### Issue: "GEMINI_API_KEY not set"
```bash
# Add to .env file
echo "GEMINI_API_KEY=your-actual-api-key" >> .env

# Verify it's set
cat .env | grep GEMINI_API_KEY
```

### Issue: "Ingestion taking too long or failing"
```bash
# Check logs in another terminal
tail -f /tmp/ingestion.log

# The 2-second rate limiting is intentional (prevents API throttling)
# 348 books × 2 sec minimum = 11.6 minutes minimum
# Plus actual Gemini API response time = 20-30 minutes total
```

---

## 📝 Quick Reference Commands

```bash
# Start infrastructure
docker-compose up -d && sleep 10

# Build binaries
go build -o /tmp/ingest ./cmd/ingest && go build -o /tmp/server ./cmd/server

# Run ingestion (Phase 3)
DB_HOST=127.0.0.1 QDRANT_HOST=127.0.0.1 /tmp/ingest

# Start API server (Phase 4)
DB_HOST=127.0.0.1 QDRANT_HOST=127.0.0.1 /tmp/server

# Test recommendations (Phase 5)
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "your search query here"}'

# Clean up after testing
docker-compose down
```

---

## 🎓 Understanding the System

### Data Flow
```
CSV File (348 books)
    ↓
CSV Loader
    ↓
MySQL Database
    ↓
Ingestion Service
    ↓ (for each book)
Gemini LLM → Description JSON (3 aspects)
    ↓
Embedding Model → 768-dim vector
    ↓
Qdrant Collection (books_knowledge)
    ↓
API Server
    ↓ (on recommendation request)
Vector Search + LLM Reasoning
    ↓
JSON Response with Recommendations
```

### Key Files
- `cmd/ingest/main.go` - Data ingestion CLI
- `cmd/server/main.go` - API server
- `internal/service/ingest.go` - Ingestion business logic
- `internal/loader/csv_loader.go` - CSV parsing
- `internal/repository/mysql/client.go` - Database access
- `internal/repository/vector/client.go` - Qdrant access

---

## ✅ Success Indicators

You'll know the system is working when:

1. ✅ All 348 books appear in MySQL
2. ✅ Each book has generated descriptions (JSON with 3 aspects)
3. ✅ Qdrant contains 1,044 vectors (348 books × 3 aspects)
4. ✅ API server returns 200 OK on `/health`
5. ✅ API recommendation queries return relevant book suggestions
6. ✅ Recommendations include matched books with relevance scores
7. ✅ LLM provides personalized explanations for each recommendation

---

## 📞 Next Steps

After successful E2E testing:

1. **Production Deployment**: Use the same process with actual infrastructure
2. **Scale to Larger Datasets**: The system handles larger CSV files with the same pipeline
3. **Customize RAG Logic**: Modify `internal/service/rag.go` for different recommendation strategies
4. **Add More Features**: Implement user preferences, collaborative filtering, etc.

---

**Last Updated**: January 6, 2026  
**Status**: ✅ Ready for Complete E2E Testing
