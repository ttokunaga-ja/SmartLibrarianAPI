# CodingAgent自律実装用タスクリスト (Implementation Roadmap)

**プロジェクト:** 書籍推薦RAGシステム (Gemini 3 Pro + Qdrant + Go)
**技術スタック:** Go 1.25+, Docker, MySQL 8.0, Qdrant, Gemini API
**現在日時:** 2026-01-06

---

## Phase 1: インフラストラクチャとプロジェクト初期化
**目的:** コンテナ環境の立ち上げとGoプロジェクトの土台作成。

### Task List
1.  **Project Setup**
    *   `go mod init book-rag-agent` を実行。
    *   必要なディレクトリ構成を作成 (`cmd/`, `internal/`, `pkg/`, `config/`)。
2.  **Docker Environment**
    *   `docker-compose.yml` を作成。
        *   **MySQL Service**: Image `mysql:8.0`, Port `3306`, Environment `MYSQL_ROOT_PASSWORD`, `MYSQL_DATABASE`.
        *   **Qdrant Service**: Image `qdrant/qdrant:latest`, Port `6333`.
        *   **Persistence**: MySQLとQdrantのデータを永続化するVolume設定。
3.  **Environment Variables**
    *   `.env.example` を作成し、`.env` にコピー。
    *   必須変数: `GEMINI_API_KEY`, `DB_DSN`, `QDRANT_HOST`.
4.  **Database Migration (MySQL)**
    *   `scripts/init.sql` を作成。
    *   `books` テーブル定義（`description_summary`, `description_technical`, `description_usecase` を含む）。
    *   初期データ（ID=6, ID=9の書籍データ）のINSERT文を用意。

### Definition of Done (DoD)
*   [ ] `docker-compose up -d` でエラーなくコンテナが起動する。
*   [ ] MySQLに外部から接続でき、`books` テーブルが存在する。
*   [ ] QdrantのWeb UI (http://localhost:6333/dashboard) にアクセスできる。

---

## Phase 2: コアモジュール実装 (DB & API Clients)
**目的:** 各ミドルウェアおよびGemini APIへの接続クライアントの実装。

### Task List
1.  **MySQL Client (`internal/repository/mysql`)**
    *   `gorm.io/gorm` または `database/sql` を用いてDB接続関数を実装。
    *   `Book` 構造体の定義（JSONカラムのUnmarshal対応）。
2.  **Qdrant Client (`internal/repository/vector`)**
    *   Qdrant Go Clientを用いて接続確立。
    *   Collection `books_knowledge` の作成ロジック実装 (Vector Size: 768, Distance: Cosine)。
    *   Collectionが存在しない場合のみ作成する初期化関数。
3.  **Gemini Client (`internal/llm`)**
    *   `google.golang.org/genai` (想定SDK) のクライアント初期化。
    *   モデル定数の定義:
        *   `ModelName = "gemini-3.0-pro"`
        *   `EmbeddingModel = "gemini-embedding-001"`

### Definition of Done (DoD)
*   [ ] Goの`main`関数から各クライアントの接続確認テストが通る。
*   [ ] Qdrant上に `books_knowledge` コレクションが作成されていることが確認できる。

---

## Phase 3: データ取り込みと構造化 (Ingestion Logic)
**目的:** 書籍データをGeminiで「3つの側面」に拡張し、ベクトルDBへ登録する。**本システムの核心部分。**

### Task List
1.  **Description Generator (`internal/llm/generator.go`)**
    *   Gemini 3 Proへのプロンプト実装。
    *   **要件**: 書籍タイトル・著者から「概要」「技術」「メリット」の3要素を持つJSON配列文字列を生成させる。
    *   JSONパース処理の実装。
2.  **Embedding Service (`internal/llm/embedder.go`)**
    *   テキスト入力を受け取り、`gemini-embedding-001` でベクトル(`[]float32`)を返す関数。
3.  **Ingestion Service (`internal/service/ingest.go`)**
    *   MySQLから説明文が空の書籍を取得。
    *   Generatorを呼び出し、結果をMySQLの `description_json` に保存。
    *   生成された3つのテキストをそれぞれEmbedding。
    *   QdrantへUpsertするロジック (Payloadに `book_id`, `chunk_type` を付与)。
4.  **CLI Command**
    *   `cmd/ingest/main.go` を作成し、手動でデータ取り込みを実行できるエントリーポイントを作る。

### Definition of Done (DoD)
*   [ ] `go run cmd/ingest/main.go` を実行すると、MySQLの `description_json` が埋まる。
*   [ ] Qdrantで `book_id=6` を検索すると、3つのPoint（概要・技術・メリット）が格納されていることが確認できる。

---

## Phase 4: 検索ロジックと回答生成 (Retrieval & RAG)
**目的:** ユーザー入力を解釈し、ハイブリッド検索を行い、最終回答を生成する。

### Task List
1.  **Query Analyzer (`internal/service/search/analyzer.go`)**
    *   ユーザー入力をGeminiに投げ、`SearchQuery` (検索語) と `FilterConditions` (価格等) をJSONで抽出。
2.  **Hybrid Searcher (`internal/service/search/retriever.go`)**
    *   抽出したキーワードをEmbedding。
    *   Qdrantに対し、ベクトル検索 + Payload Filter (価格など) を実行。
3.  **Result Aggregator (`internal/service/search/aggregator.go`)**
    *   検索結果（複数のPoint）を `book_id` でグルーピング。
    *   同一BookID内で最もスコアが高いものを代表スコアとするロジック実装。
    *   MySQLから詳細情報をFetchして結合。
4.  **Response Generator (`internal/service/rag/responder.go`)**
    *   上位3件の書籍情報と、ヒットした理由（Matched Chunk）をGeminiに渡す。
    *   JSON形式 (`recommendations` 配列) で最終回答を生成するプロンプト実装。

### Definition of Done (DoD)
*   [ ] テストコードを作成し、ダミーの入力（例:「安いJavaの本」）に対して、論理的に正しいJSONが返ってくることを確認する。

---

## Phase 5: APIサーバー実装 (Interface)
**目的:** 外部(Android)からのアクセスを受け付けるHTTPサーバーの構築。

### Task List
1.  **HTTP Server Setup**
    *   Framework (Echo, Gin, or Standard `net/http`) のセットアップ。
    *   Middleware設定 (CORS, Logger, Recovery)。
2.  **API Handler (`internal/handler/recommend.go`)**
    *   `POST /api/v1/recommend` の定義。
    *   Request Body (`query`, `user_context`) のバリデーション。
    *   Phase 4で作成したServiceの呼び出し。
    *   Response Body のJSONシリアライズ。
3.  **Main Entrypoint (`cmd/server/main.go`)**
    *   DI (Dependency Injection) の構成。全コンポーネントを初期化してサーバー起動。

### Definition of Done (DoD)
*   [ ] `curl` または Postman で `POST /api/v1/recommend` を叩き、期待するJSONレスポンスが返ってくる。
    ```bash
    curl -X POST http://localhost:8080/api/v1/recommend \
      -H "Content-Type: application/json" \
      -d '{"query": "初心者向けのJavaの本"}'
    ```

---

## Phase 6: 最終確認とドキュメント
**目的:** 品質担保と引き継ぎ資料作成。

### Task List
1.  **Refactoring & Cleanup**
    *   エラーハンドリングの統一。
    *   不要なログ出力の削除。
2.  **README.md**
    *   起動方法、環境変数、API仕様の記述。
3.  **Self-Correction Review**
    *   要件定義書との乖離がないか最終チェック（特に「LLM駆動チャンキング」が正しく動いているか）。

---

### エージェントへの指示のヒント
実装を開始する際は、**「Phase 1を実行してください」** というようにフェーズ単位で指示を出し、DoD（完了条件）を満たしたことを確認してから次のフェーズへ進ませてください。これにより、複雑な依存関係によるエラーを防げます。