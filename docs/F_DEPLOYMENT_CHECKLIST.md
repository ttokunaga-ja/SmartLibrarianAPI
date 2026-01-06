# Deployment Checklist

## Pre-Deployment Verification

- [ ] All Go files compile successfully
  ```bash
  go build ./...
  ```
- [ ] Both binaries exist and are executable
  ```bash
  ls -lh ingest server
  ```
- [ ] go.mod and go.sum are up to date
  ```bash
  go mod tidy
  ```
- [ ] All documentation is present
  ```bash
  ls -1 *.md
  ```

## Environment Setup

- [ ] `.env` file created with all required variables
  ```bash
  GEMINI_API_KEY=<your_key>
  DB_HOST=localhost
  DB_PORT=3306
  DB_USER=bookuser
  DB_PASSWORD=bookpass
  DB_NAME=book_db
  QDRANT_HOST=localhost
  SERVER_PORT=8080
  ```
- [ ] Gemini API key is valid and has quota
- [ ] MySQL credentials are correct
- [ ] Qdrant host is reachable

## Infrastructure Deployment

- [ ] Docker and Docker Compose are installed
- [ ] docker-compose.yml file is present
  ```bash
  cat scripts/docker-compose.yml | grep -E "(mysql|qdrant)"
  ```
- [ ] MySQL and Qdrant services start successfully
  ```bash
  docker-compose -f scripts/docker-compose.yml up -d
  ```
- [ ] Services are healthy
  ```bash
  docker-compose -f scripts/docker-compose.yml ps
  ```
- [ ] MySQL port 3306 is accessible
  ```bash
  nc -zv localhost 3306
  ```
- [ ] Qdrant port 6333 is accessible
  ```bash
  curl -s http://localhost:6333/health
  ```

## Data Preparation

- [ ] Book data is present
  ```bash
  ls -l data/BookList.csv
  ```
- [ ] Database schema is initialized
  ```bash
  # Check if tables exist
  docker-compose -f scripts/docker-compose.yml exec mysql mysql -u bookuser -pbookpass book_db -e "SHOW TABLES;"
  ```

## Data Ingestion

- [ ] Ingest binary is compiled
  ```bash
  go build -o ingest ./cmd/ingest
  ```
- [ ] Run ingestion pipeline
  ```bash
  ./ingest
  ```
- [ ] Verify data was ingested
  ```bash
  # Check book count in MySQL
  docker-compose -f scripts/docker-compose.yml exec mysql mysql -u bookuser -pbookpass book_db -e "SELECT COUNT(*) FROM books;"
  ```
- [ ] Verify embeddings were stored
  ```bash
  # Check Qdrant collection
  curl -s http://localhost:6333/collections/books_knowledge | jq '.result.vectors_count'
  ```

## Server Deployment

- [ ] Server binary is compiled
  ```bash
  go build -o server ./cmd/server
  ```
- [ ] Start the HTTP server
  ```bash
  ./server
  ```
- [ ] Server initializes without errors
  ```bash
  # Check logs for "Book Recommendation RAG System Started!"
  ```
- [ ] Server is listening on configured port
  ```bash
  netstat -tlnp | grep 8080
  ```

## API Testing

- [ ] Health endpoint works
  ```bash
  curl -X GET http://localhost:8080/health
  # Expected: {"status":"ok","service":"book-recommendation-rag"}
  ```
- [ ] Recommendation endpoint accepts requests
  ```bash
  curl -X POST http://localhost:8080/api/v1/recommend \
    -H "Content-Type: application/json" \
    -d '{"query":"JavaScript books"}'
  ```
- [ ] Results are returned with proper structure
  ```bash
  # Check response includes: status, query, count, recommendations array
  ```
- [ ] Error handling works correctly
  ```bash
  # Test with empty query
  curl -X POST http://localhost:8080/api/v1/recommend \
    -H "Content-Type: application/json" \
    -d '{"query":""}'
  # Expected: 400 error with message
  ```

## Production Hardening

- [ ] CORS is configured for your domain
- [ ] API rate limiting is considered (implement if needed)
- [ ] Authentication/authorization is in place or planned
- [ ] Logging is configured for all components
- [ ] Error monitoring is set up (e.g., Sentry)
- [ ] Database backups are scheduled
- [ ] Vector database backups are scheduled

## Monitoring & Maintenance

- [ ] Health check is running periodically
  ```bash
  watch -n 5 'curl -s http://localhost:8080/health | jq'
  ```
- [ ] Server logs are being collected
- [ ] Database query performance is monitored
- [ ] Qdrant performance is monitored
- [ ] API response times are tracked

## Documentation

- [ ] README.md is accessible to users
- [ ] API documentation is published
- [ ] Troubleshooting guide is available
- [ ] Setup instructions are clear
- [ ] Team is trained on system operation

## Rollback Plan

- [ ] Previous version is available if needed
- [ ] Database backup exists before deployment
- [ ] Qdrant snapshot exists before deployment
- [ ] Rollback procedure is documented
- [ ] Team knows rollback process

## Post-Deployment

- [ ] Monitor error logs for first 24 hours
- [ ] Verify all user queries are processed correctly
- [ ] Check database growth rate
- [ ] Monitor API response times
- [ ] Validate vector search quality
- [ ] Check Gemini API usage and costs
- [ ] Collect user feedback

## Completion

- [ ] All checklist items completed
- [ ] System is stable and performant
- [ ] Team is confident in operation
- [ ] Documentation is current
- [ ] Monitoring is active

**Deployment Status**: [READY / NOT READY]

**Deployment Date**: _______________
**Deployed By**: _______________
**Notes**: 
```
[Add any special notes or issues here]
```
