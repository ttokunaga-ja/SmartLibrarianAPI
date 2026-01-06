#!/usr/bin/env bash
LOG="ingest_monitor.log"
PIDFILE="ingest_monitor.pid"

echo "=== Ingest Monitor started at $(date --rfc-3339=seconds) ===" >> "$LOG"

while true; do
  TS=$(date --rfc-3339=seconds)
  PROCESSED=$(grep -c "✓ Successfully ingested book" ingest_full.log || true)
  FOUND=$(grep -m1 "Found .* books to process" ingest_full.log | sed -E 's/.*Found ([0-9]+) books.*/\1/' || echo 0)
  MYSQL_COUNTS=$(docker exec book-rag-mysql mysql -u bookuser -pbookpass book_db -e "SELECT SUM(CASE WHEN description_summary IS NOT NULL AND description_summary!='' THEN 1 ELSE 0 END) as with_summary, SUM(CASE WHEN description_technical IS NOT NULL AND description_technical!='' THEN 1 ELSE 0 END) as with_technical, SUM(CASE WHEN description_usecase IS NOT NULL AND description_usecase!='' THEN 1 ELSE 0 END) as with_usecase FROM books;" 2>/dev/null | tail -n +2)
  Q_COUNT=$(curl -s http://localhost:6333/collections/books_knowledge | jq '.result.points_count' || echo 0)
  ERRORS=$(grep -E "Failed|error|429|503" ingest_full.log | tail -n 10 || true)

  echo "[$TS] Snapshot: processed=$PROCESSED / total=$FOUND; MySQL: $MYSQL_COUNTS; Qdrant points: $Q_COUNT" >> "$LOG"
  if [ -n "$ERRORS" ]; then
    echo "[$TS] Recent errors:" >> "$LOG"
    echo "$ERRORS" >> "$LOG"
  fi

  # Also print a short status line to a separate quick status file for convenience
  echo "[$TS] processed=$PROCESSED/$FOUND qdrant=$Q_COUNT" > ingest_monitor_status.txt

  sleep 60
done
