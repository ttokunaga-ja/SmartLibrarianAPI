# Gemini Batch API 実装ガイド

## 概要
書籍データの Description 生成を **Gemini Batch Processing API** で実行する実装を完了しました。

### 主な特徴
- ✅ **複数冊をまとめて処理**: 20冊単位（設定可能）で Batch API に送信
- ✅ **API呼び出し削減**: 個別呼び出しから 20分の1に削減
- ✅ **非同期ポーリング**: バッチの完了をポーリングして結果取得
- ✅ **並列ワーカー対応**: 複数バッチを並列処理可能
- ✅ **環境変数制御**: レート制限とワーカー数を動的に設定

---

## 実装内容

### 1. Batch API クライアント (`internal/llm/batch.go`)

```go
// 複数冊の Description を一度に生成
func (c *Client) GenerateBatchDescriptionsRESTAPI(
    ctx context.Context,
    books []struct { ID uint; Title string; Author string },
    modelName string,
    systemPrompt string,
) (map[uint][]string, error)
```

**処理フロー**:
```
① 複数冊をバッチリクエストに変換
   ↓
② Gemini Batch API に POST
   ↓
③ Batch ID を取得
   ↓
④ Status をポーリング（5秒間隔、最大30分）
   ↓
⑤ COMPLETED 状態で結果を JSONL で取得
   ↓
⑥ book_id ごとに descriptions をパース
```

### 2. バッチ処理サービス (`internal/service/batch_ingest.go`)

#### (1) 基本バッチ処理
```go
func (s *BatchIngestionService) RunBatchIngestion(ctx context.Context, limit int) error
```

**特徴**:
- 指定冊数を BATCH_SIZE（デフォルト20）の単位で分割
- 各バッチを Batch API に送信
- MySQL と Qdrant に保存
- バッチ間に遅延（BATCH_DELAY_SECONDS）

**実行時間の目安**:
- 100冊: 約5～10分（Batch API のキュー待ちを含む）
- 500冊: 約20～30分

#### (2) 並列バッチ処理
```go
func (s *BatchIngestionService) RunParallelBatchIngestion(ctx context.Context, limit int) error
```

**特徴**:
- ワーカープール（デフォルト3ワーカー）で複数バッチを並列処理
- 各ワーカーが独立して Batch API を呼び出し
- I/O待機時間を有効活用

**実行時間の目安**:
- 100冊（20×5バッチ）、3ワーカー: 約8～12分
- 500冊（20×25バッチ）、3ワーカー: 約25～35分

---

## 使用方法

### パターン1: 基本的なバッチ処理

```bash
# .env の設定
BATCH_ENABLED=true
BATCH_SIZE=20
BATCH_DELAY_SECONDS=1
INGEST_SAMPLE_SIZE=0  # 0 = すべて処理

# 実行
go run ./cmd/ingest
```

**出力例**:
```
📦 Processing batch [1-20] of 100 books
✅ Batch submitted with name: batches/abc123def456
📊 Batch batches/abc123def456 state: QUEUED (attempt 1/360)
📊 Batch batches/abc123def456 state: IN_PROGRESS (attempt 5/360)
📊 Batch batches/abc123def456 state: COMPLETED (attempt 12/360)
✅ Batch API returned descriptions for 20 books
  ✓ Book 1 processed successfully
  ✓ Book 2 processed successfully
  ...
✅ Batch completed: 20/20 books processed
```

### パターン2: 並列バッチ処理（推奨）

```bash
# .env の設定
BATCH_ENABLED=true
PARALLEL_BATCH_ENABLED=true
BATCH_SIZE=20
WORKER_COUNT=4  # 並列度の調整

# 実行
go run ./cmd/ingest
```

**出力例**:
```
🚀 Using Gemini Batch API for processing
🔄 Parallel batch processing enabled
Split into 5 batches (size 20), processing with 4 workers
[Worker 0] Processing batch of 20 books
[Worker 1] Processing batch of 20 books
[Worker 2] Processing batch of 20 books
[Worker 3] Processing batch of 20 books
...
[Worker 0] ✅ Batch API returned 20 descriptions
[Worker 0] ✅ Completed 20 books
```

### パターン3: 従来の順序処理に戻す

```bash
# .env の設定
BATCH_ENABLED=false

# 実行（1冊ずつ処理、レート制限あり）
go run ./cmd/ingest
```

---

## 環境変数リファレンス

| 変数 | デフォルト | 説明 |
|-----|----------|------|
| `BATCH_ENABLED` | `true` | バッチ処理を有効化（true/false） |
| `BATCH_SIZE` | `20` | 1バッチの冊数（10-50推奨） |
| `BATCH_DELAY_SECONDS` | `1` | バッチ間の遅延（秒） |
| `PARALLEL_BATCH_ENABLED` | `false` | 並列処理を有効化 |
| `WORKER_COUNT` | `3` | ワーカー数（並列処理時） |
| `LLM_MAX_RETRIES` | `3` | 埋め込み生成のリトライ回数 |
| `INGEST_SAMPLE_SIZE` | `0` | 処理冊数上限（0=すべて） |

---

## API コスト比較

### 100冊処理時

| 方式 | API呼び出し | 予想時間 | 相対コスト |
|------|-----------|--------|----------|
| 順序処理 | 400回* | 5～10分 | 1x |
| 基本バッチ（BATCH_SIZE=20） | 25回 | 5～10分 | 0.06x ✅ |
| 並列バッチ（WORKER_COUNT=4） | 25回 | 3～5分 | 0.06x ✅ |

*書籍あたり: Description生成1回 + 埋め込み3回 = 4回

---

## トラブルシューティング

### ⚠️  Batch がタイムアウト
- **症状**: 30分以上待機しても COMPLETED にならない
- **原因**: Batch API キュー混雑、Quota 消費
- **対応**:
  ```bash
  BATCH_SIZE=10  # バッチサイズを小さくする
  BATCH_DELAY_SECONDS=5  # バッチ間の遅延を増やす
  ```

### ⚠️  "quota" エラー
- **症状**: `quotafailure` エラーが頻発
- **原因**: Gemini API の Quota 超過
- **対応**:
  ```bash
  LLM_MAX_RETRIES=5
  BATCH_DELAY_SECONDS=10
  # または Quota を確認: https://console.cloud.google.com/
  ```

### ⚠️  Qdrant への Upsert が遅い
- **症状**: Batch API は完了しても Qdrant 書き込みが遅い
- **原因**: 埋め込み生成がボトルネック
- **対応**:
  ```bash
  WORKER_COUNT=6  # ワーカー数を増やす
  ```

---

## パフォーマンス最適化

### 推奨設定（本番環境）

```bash
# .env
BATCH_ENABLED=true
PARALLEL_BATCH_ENABLED=true
BATCH_SIZE=30          # Batch API の効率を最大化
WORKER_COUNT=4         # CPU コア数に応じて調整
BATCH_DELAY_SECONDS=2
LLM_MAX_RETRIES=4
```

### 監視ポイント

1. **Batch API のキュー時間**
   ```
   📊 Batch state: QUEUED (attempt 1/360)  ← ここまでの時間
   ```

2. **書き込み時間**
   ```
   ✓ Ingested chunk 'summary' (Point ID: ...)  ← 複数回出現
   ```

3. **エラーレート**
   - `⚠️  Failed to ...` の出現頻度を監視
   - 10%以上の失敗率なら BATCH_SIZE を減らす

---

## ファイル一覧

### 新規ファイル
- `internal/llm/batch.go` - Batch API クライアント実装
- `internal/service/batch_ingest.go` - バッチ処理サービス

### 修正ファイル
- `cmd/ingest/main.go` - Batch API 処理の呼び出し
- `.env` - バッチ処理設定を追加

---

## 次のステップ

### ① 小規模テスト（推奨）
```bash
INGEST_SAMPLE_SIZE=10 \
BATCH_ENABLED=true \
go run ./cmd/ingest
```

### ② 本番実行
```bash
BATCH_ENABLED=true \
PARALLEL_BATCH_ENABLED=true \
BATCH_SIZE=30 \
WORKER_COUNT=4 \
go run ./cmd/ingest
```

### ③ 既存データのリセット（再実行時）
```bash
# MySQL の description カラムをクリア
mysql -u bookuser -pYourPasswordHere book_db \
  -e "UPDATE books SET description_summary='', description_technical='', description_usecase='';"

# Qdrant をクリア
curl -X DELETE http://localhost:6333/collections/books_knowledge
```

---

## 参考資料

- [Gemini Batch Processing API ドキュメント](https://ai.google.dev/docs/batch_processing)
- [API コスト計算](https://ai.google.dev/pricing)
- 要件ドキュメント: [docs/A_REQUIREMENTS.md](../A_REQUIREMENTS.md#step-3-最終回答生成)
