# 🧪 API 動作検証ガイド - curl実践テスト

**目的**: プロジェクト完成確認として、実際にAPIを動作させて検証  
**対象**: Book Recommendation RAG System  
**テスト環境**: WSL2 / Linux  
**推定時間**: 5分（セットアップ含む）  

---

## 📋 検証フロー概要

```
[Docker起動] → [APIサーバー起動] → [curl テスト実行] → [レスポンス確認]
   (1分)        (1分)            (3分)              (確認)
```

---

## 1️⃣ 事前準備: Dockerコンテナ起動確認

### Step 1-1: Docker コンテナの状態確認

```bash
docker-compose ps
```

**期待される出力**:
```
NAME              IMAGE                           STATUS
book-rag-mysql    mysql:8.0                      Up (healthy)
book-rag-qdrant   qdrant/qdrant:latest           Up (healthy)
```

**トラブル対応**:
```bash
# コンテナが起動していない場合
docker-compose up -d

# 起動待機 (健全性チェックを待つ)
sleep 15
docker-compose ps
```

### Step 1-2: MySQL 接続確認

```bash
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db -e "SELECT COUNT(*) as total_books FROM books;" 2>/dev/null || echo "MySQL not ready yet"
```

**期待される出力**:
```
total_books
348
```

### Step 1-3: Qdrant 接続確認

```bash
curl -s http://127.0.0.1:6333/collections | jq '.result.collections[0].name' 2>/dev/null || echo "Qdrant not ready yet"
```

**期待される出力**:
```
"books_knowledge"
```

---

## 2️⃣ APIサーバー起動

### ワンライナー: APIサーバーの起動

```bash
DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=bookuser DB_PASSWORD=bookpass DB_NAME=book_db QDRANT_HOST=127.0.0.1 QDRANT_PORT=6333 go run cmd/server/main.go
```

**または（.env ファイル使用時）**:

```bash
go run cmd/server/main.go
```

**期待される出力**:
```
🚀 Starting Book Recommendation API Server...
📚 Loading environment configuration...
🔧 Initializing services...
✅ Database connection: OK
✅ Vector store connection: OK
✅ LLM client: OK
🌐 HTTP Server listening on :8080
```

**サーバーの起動確認**:
```bash
# 別のターミナルで実行
sleep 2
curl http://localhost:8080/health | jq .
```

**期待される出力**:
```json
{
  "status": "ok",
  "service": "book-recommendation-rag"
}
```

✅ **Server Ready** → テストシナリオへ進む

---

## 3️⃣ CURL テストシナリオ

### 【Scenario A】基本検索: 初心者向けJavaの本

**目的**: キーワード検索と基本的なレコメンデーション機能の検証

```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "初心者向けのJavaの本"}'
```

**確認点**:
- ✅ HTTP 200 でレスポンス返却
- ✅ `recommendations` 配列に複数の書籍が含まれている
- ✅ 各書籍に `relevance_score` (0.0-1.0) が付与されている
- ✅ `reason` フィールドに推薦理由が記載されている

**期待されるレスポンス** (サンプル):
```json
{
  "status": "success",
  "query": "初心者向けのJavaの本",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 12,
      "title": "増補改訂版Java言語で学ぶデザインパターン入門",
      "author": "結城 浩",
      "price": 3990,
      "isbn": "978-4815609642",
      "matched_aspect": "overview",
      "relevance_score": 0.94,
      "reason": "Java初心者向けの実践的な解説書。デザインパターンを通じて言語の基礎から応用まで学べます。"
    },
    {
      "rank": 2,
      "book_id": 2,
      "title": "ゲーム開発のための物理シミュレーション入門",
      "author": "David M.Bourg",
      "price": 4410,
      "isbn": "427406526X",
      "matched_aspect": "technical",
      "relevance_score": 0.85,
      "reason": "Javaの応用例として、ゲーム開発での実践的な物理計算を学べます。"
    }
  ],
  "count": 2
}
```

**デバッグ用**: 見やすいフォーマット表示

```bash
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "初心者向けのJavaの本"}' | jq '.recommendations[] | {title: .title, author: .author, score: .relevance_score, reason: .reason}'
```

---

### 【Scenario B】フィルタ検索: 価格条件付き検索

**目的**: LLMが価格条件を抽出し、DBフィルタが機能しているか検証

```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "2000円以下で買えるプログラミング本"}'
```

**確認点**:
- ✅ HTTP 200 でレスポンス返却
- ✅ **返ってくるすべての書籍の `price` が 2000 円以下**
- ✅ LLMが「2000円以下」という条件を理解している
- ✅ Qdrant/MySQL フィルタが正常に動作

**期待されるレスポンス** (サンプル):
```json
{
  "status": "success",
  "query": "2000円以下で買えるプログラミング本",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 15,
      "title": "Effective Java",
      "author": "Joshua Bloch",
      "price": 1980,
      "isbn": "9784532148683",
      "matched_aspect": "technical",
      "relevance_score": 0.92,
      "reason": "プログラミングの実践的なベストプラクティスを学べ、予算内で高品質な内容を提供します。"
    },
    {
      "rank": 2,
      "book_id": 25,
      "title": "プログラミング言語Go",
      "author": "Alan A. A. Donovan",
      "price": 1800,
      "isbn": "9784621300534",
      "matched_aspect": "overview",
      "relevance_score": 0.87,
      "reason": "Go言語の基礎から応用まで学べ、予算内で十分な学習リソースが得られます。"
    }
  ],
  "count": 2
}
```

**価格確認用スクリプト**:
```bash
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "2000円以下で買えるプログラミング本"}' | jq '.recommendations[] | {title: .title, price: .price} | select(.price <= 2000)'
```

**検証結果の確認**:
```bash
# すべての推薦書籍が2000円以下であることを確認
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "2000円以下で買えるプログラミング本"}' | jq '[.recommendations[] | .price] | max'
```

出力が `2000` 以下なら **✅ フィルタ正常動作**

---

### 【Scenario C】コンテキスト検索: 文脈を考慮した検索

**目的**: 直接的なキーワードなしでも、LLMが文脈を理解して推薦できるか検証

```bash
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{
    "query": "Androidアプリ開発の基礎を知りたい。ただし、Java未経験で、まずは言語の基礎から学びたい"
  }'
```

**確認点**:
- ✅ HTTP 200 でレスポンス返却
- ✅ 「Android」と直接関係ない本（例: Java基礎本）も推薦されている
- ✅ LLMが「基礎を学ぶ」という文脈を理解している
- ✅ `reason` に「基礎」「未経験」などの文脈への言及がある

**期待されるレスポンス** (サンプル):
```json
{
  "status": "success",
  "query": "Androidアプリ開発の基礎を知りたい。ただし、Java未経験で、まずは言語の基礎から学びたい",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 12,
      "title": "増補改訂版Java言語で学ぶデザインパターン入門",
      "author": "結城 浩",
      "price": 3990,
      "isbn": "978-4815609642",
      "matched_aspect": "overview",
      "relevance_score": 0.96,
      "reason": "Androidアプリ開発に必須のJava言語を、初心者向けの丁寧な解説で学べます。デザインパターンの理解は、プロフェッショナルなアプリ開発に必須です。"
    },
    {
      "rank": 2,
      "book_id": 7,
      "title": "Eclipse 3.4完全攻略",
      "author": "技術評論社編集部",
      "price": 2940,
      "isbn": "9784774139791",
      "matched_aspect": "technical",
      "relevance_score": 0.84,
      "reason": "Javaの開発環境Eclipseについて、初心者向けに詳しく解説。Androidアプリ開発時の統合開発環境の基本操作が習得できます。"
    }
  ],
  "count": 2
}
```

**コンテキスト理解度の確認**:
```bash
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{
    "query": "Androidアプリ開発の基礎を知りたい。ただし、Java未経験で、まずは言語の基礎から学びたい"
  }' | jq '.recommendations[] | {title: .title, reason: .reason}'
```

**検証ポイント**:
- `reason` に「基礎」「未経験」「基盤」などのキーワードが含まれているか
- Java関連の書籍が推薦されているか
- 関連技術（Eclipse等）も含まれているか

---

## 4️⃣ レスポンス構造の詳細解説

### JSON レスポンス全体構造

```
{
  "status": string,              // "success" | "error"
  "query": string,               // 入力クエリ
  "recommendations": [           // 推薦書籍の配列
    {
      "rank": number,            // 推薦順位 (1, 2, 3...)
      "book_id": number,         // 書籍ID (DB primary key)
      "title": string,           // 書籍タイトル
      "author": string,          // 著者名
      "price": number,           // 価格 (¥)
      "isbn": string,            // ISBN コード
      "matched_aspect": string,  // マッチした側面 ("overview" | "technical" | "benefits")
      "relevance_score": number, // 関連度スコア (0.0 ~ 1.0)
      "reason": string           // 推薦理由（LLMによる自然言語説明）
    },
    ...
  ],
  "count": number                // 返った推薦数
}
```

### 各フィールドの意味

| フィールド | 型 | 説明 | 例 |
|----------|-----|------|-----|
| `status` | string | リクエスト結果の状態 | `"success"` / `"error"` |
| `query` | string | ユーザーの入力クエリ（エコーバック） | `"初心者向けのJavaの本"` |
| `rank` | number | 推薦の順位 | `1`, `2`, `3` |
| `book_id` | number | MySQL の `books` テーブルの ID | `12` |
| `title` | string | CSV から取得した書籍タイトル | `"増補改訂版Java言語で学ぶデザインパターン入門"` |
| `author` | string | CSV から取得した著者 | `"結城 浩"` |
| `price` | number | 価格（¥） | `3990` |
| `isbn` | string | ISBN コード | `"978-4815609642"` |
| `matched_aspect` | string | **マッチした側面**（重要） | `"overview"` / `"technical"` / `"benefits"` |
| `relevance_score` | number | **0.0 ～ 1.0 の関連度スコア** | `0.94`, `0.85` |
| `reason` | string | **LLM が生成した推薦理由** | 下記参照 |
| `count` | number | 返された推薦数 | `2`, `5` |

### `matched_aspect` と Vector Search の関係

RAG システムでは、各書籍ごとに **3つの側面** のベクトルが Qdrant に保存されています：

```
Book ID 12 (Javaデザインパターン入門)
├─ [Vector] overview     → 「Javaの基礎から学ぶ」という側面
├─ [Vector] technical    → 「デザインパターンの実装テクニック」という側面
└─ [Vector] benefits     → 「プロとしての実装スキルが身につく」という側面
```

クエリが Qdrant で検索されるとき、どの側面にマッチしたかが `matched_aspect` に記録されます：

- **`"overview"`**: ユーザーのクエリが「書籍の概要・主題」と関連が高い
- **`"technical"`**: ユーザーのクエリが「技術的な詳細」と関連が高い
- **`"benefits"`**: ユーザーのクエリが「学習効果・メリット」と関連が高い

### `reason` フィールドの生成メカニズム

`reason` は **Gemini LLM によって動的に生成** されます：

```
入力: {
  query: "初心者向けのJavaの本",
  matched_book: {title: "増補改訂版Java言語で学ぶデザインパターン入門", ...},
  matched_aspect: "overview"
}

LLM処理:
  "Java初心者向けの実践的な解説書。デザインパターンを通じて言語の基礎から応用まで学べます。"

出力: reason フィールドに格納
```

つまり、毎回のリクエストで **LLM がクエリと書籍情報をもとに、その場で推薦理由を生成** しているため、同じクエリでも理由の表現が多少異なる可能性があります。

---

## 5️⃣ トラブルシューティング

### 問題: `curl: (7) Failed to connect to localhost port 8080`

```bash
# サーバーが起動しているか確認
ps aux | grep "[g]o run cmd/server"

# サーバーを再起動
go run cmd/server/main.go
```

### 問題: `curl: (52) Empty reply from server`

```bash
# サーバーが正常に起動しているか確認（ヘルスチェック）
curl -v http://localhost:8080/health

# ログを確認
tail -50 /tmp/server.log  # (ログファイルがあれば)
```

### 問題: `"status": "error", "error": "database connection failed"`

```bash
# MySQL が起動しているか確認
docker-compose ps | grep mysql

# 起動していなければ起動
docker-compose up -d mysql
sleep 15

# MySQL 接続テスト
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db -e "SELECT 1"
```

### 問題: `"status": "error", "error": "vector store connection failed"`

```bash
# Qdrant が起動しているか確認
docker-compose ps | grep qdrant

# Qdrant 接続テスト
curl http://127.0.0.1:6333/collections

# 起動していなければ再起動
docker-compose restart qdrant
sleep 10
```

### 問題: 常に `"count": 0` で推薦がない

```bash
# 書籍データが MySQL に存在するか確認
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db \
  -e "SELECT COUNT(*) as total FROM books;"

# Qdrant にベクトルが保存されているか確認
curl -s http://127.0.0.1:6333/collections/books_knowledge | jq '.result.points_count'

# ベクトルがない場合は、ingestion を実行
go run cmd/ingest/main.go
```

---

## 6️⃣ 性能確認スクリプト

### 複数クエリの一括実行

```bash
#!/bin/bash
# save as: test_api.sh

echo "=== Test 1: Basic Search ==="
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "初心者向けのJavaの本"}' | jq '.count, .recommendations[0].title'

echo -e "\n=== Test 2: Price Filter ==="
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "2000円以下で買えるプログラミング本"}' | jq '[.recommendations[] | .price] | max as $max | "Max price: ¥\($max)"'

echo -e "\n=== Test 3: Context Search ==="
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "Androidアプリ開発の基礎"}' | jq '.count, .recommendations[].title'

echo -e "\n=== All Tests Complete ==="
```

実行:
```bash
bash test_api.sh
```

---

## 7️⃣ 応答時間計測

```bash
# APIレスポンス時間を計測
time curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "初心者向けのJavaの本"}' > /dev/null 2>&1
```

**期待される実行時間**: 2～5秒

---

## ✅ 検証完了チェックリスト

テストを実行して、以下をすべて確認してください：

- [ ] **Scenario A**: 初心者向けJavaの本で 2+ の推薦が返ってくる
  - [ ] 各推薦に `relevance_score` が付与されている (0.7+)
  - [ ] `reason` に日本語の説明がある

- [ ] **Scenario B**: 価格フィルタが機能する
  - [ ] すべての推薦書籍の価格が 2000円以下である
  - [ ] `reason` に「予算内」「安価」などの文言がある

- [ ] **Scenario C**: コンテキスト検索が機能する
  - [ ] Android関連のクエリでもJava基礎本が推薦されている
  - [ ] `reason` に「基礎」「初心者」などの文脈への言及がある

- [ ] **Response時間**: 2～5秒以内に返ってくる

- [ ] **エラーハンドリング**: 不正なクエリで適切なエラーが返ってくる
  - [ ] 空のクエリ: `"error": "query cannot be empty"`
  - [ ] 不正なJSON: `"error": "invalid request:..."`

すべて ✅ なら、**🎉 プロジェクト完成確認完了！**

---

## 📞 クイックリファレンス

### よく使うコマンド

```bash
# ✅ 環境確認
docker-compose ps

# ✅ サーバー起動
go run cmd/server/main.go

# ✅ ヘルスチェック
curl http://localhost:8080/health | jq .

# ✅ 基本検索
curl -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "初心者向けのJavaの本"}' | jq .

# ✅ 見やすく表示
curl -s -X POST http://localhost:8080/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query": "初心者向けのJavaの本"}' | \
  jq '.recommendations[] | {rank: .rank, title: .title, score: .relevance_score, reason: .reason}'

# ✅ データ確認
mysql -h 127.0.0.1 -u bookuser -pbookpass -D book_db \
  -e "SELECT COUNT(*) FROM books;"

# ✅ ベクトル確認
curl -s http://127.0.0.1:6333/collections/books_knowledge | jq '.result.points_count'
```

---

**作成日**: January 6, 2026  
**バージョン**: 1.0  
**ステータス**: ✅ Ready for Testing

