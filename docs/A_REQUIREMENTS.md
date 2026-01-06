# 書籍推薦RAGシステム 要件定義書（完全版）
**Version:** 2.0 (LLM-Driven Semantic Chunking対応)
**作成日:** 2026年1月6日

## 1. プロジェクト概要
本プロジェクトは、Androidアプリを利用するユーザーに対し、自然言語による高度な書籍推薦を行うRAG（Retrieval-Augmented Generation）システムのバックエンドを構築することを目的とする。

最大の特徴は、**「LLM駆動型セマンティック・チャンキング」**の導入である。書籍データ取り込み時にGemini 3 Proを用いて「検索されやすい文脈（概要・技術・ユースケース）」ごとに構造化されたテキストを生成・保存し、検索精度と回答品質を飛躍的に向上させる。

---

## 2. システムアーキテクチャ

### 2.1 技術スタック
| カテゴリ | 技術選定 | 詳細/バージョン |
| :--- | :--- | :--- |
| **Frontend** | Android Studio | Kotlin/Java, Retrofit (API Client) |
| **Backend** | Go (Golang) | 1.25+, Echo or Gin Framework |
| **RDB** | MySQL 8.0+ | 書籍マスタデータ, JSON型サポート |
| **Vector DB** | Qdrant | Docker版, マルチベクトル検索 |
| **LLM** | **Gemini 3 Pro** | 推論・データ生成・クエリ解析 |
| **Embedding** | **Gemini-Embedding-001** | `gemini-embedding-001` 統合版, 768次元 |

### 2.2 データフロー図
```mermaid
graph TD
    subgraph "Data Pipeline (Batch/Async)"
        Raw[MySQL: Raw Data] -->|Fetch| GoIngest[Go Ingestion Service]
        GoIngest -->|1. Generate Structured Desc| Gemini3[Gemini 3 Pro]
        Gemini3 -->|2. Return JSON Array| GoIngest
        GoIngest -->|3. Store JSON| MySQL
        
        GoIngest -->|4. Split & Embed Loop| EmbedModel[Gemini-Embedding-001]
        EmbedModel -->|5. Vectors x 3| GoIngest
        GoIngest -->|6. Upsert Points| Qdrant[(Qdrant)]
    end

    subgraph "Search Pipeline (Realtime)"
        User[Android App] -->|Request| GoAPI[Go API Server]
        GoAPI -->|7. Query Analysis| Gemini3
        Gemini3 -->|8. Extract Keywords + Filters| GoAPI
        GoAPI -->|9. Embed Keywords Only| GoAPI
        GoAPI -->|10. Hybrid Search (Vector + Filter)| Qdrant
        Qdrant -->|11. Filtered Top Chunks| GoAPI
        GoAPI -->|12. Aggregate by BookID| GoAPI
        GoAPI -->|13. Final Ranking| Gemini3
        Gemini3 -->|14. Response| User
    end
```

---

## 3. 機能要件：データ生成と登録 (Enrichment Phase)

従来の「固定長チャンク分割」を廃止し、LLMによる意味単位の構造化データ生成を行う。

### 3.1 Description生成 (LLM-Driven Chunking)
*   **入力**: 書籍タイトル、著者
*   **処理**: Gemini 3 Proに対し、以下の3つの側面（Aspect）を含むJSON配列を生成させる。
    1.  **Summary (概要)**: 初心者向けか、全体的なテーマ、雰囲気。
    2.  **Technical (技術)**: 具体的な言語仕様、フレームワーク名、技術的キーワード。
    3.  **Use-case (効用)**: 読了後に何ができるようになるか、解決できる課題。
*   **プロンプト仕様**:
    > 「以下の書籍を3つの視点（概要、技術詳細、実践的メリット）で解説し、各視点を要素とするJSON配列（文字列リスト）で出力せよ。」

**SRLA（Super-Intelligence Research & Logic Agent）適用:**
- バッチ（Description生成）は `models/deep-research-pro-preview-12-2025` を推奨し、タイトル・著者のみのデータから「Virtual Research Agent」のように外部知識を想定して高品質な構造化説明（summary/technical/usecase）を生成します。
- リアルタイム（Recommendation生成）は `models/gemini-3-flash-preview` を推奨し、検索でヒットした `matched_chunk` とユーザークエリを結びつける短く説得力ある理由を高速に生成します。

詳細なシステムプロンプトの例（SRLAベストプラクティス）と、Gemini API に送る cURL / JSON の具体例は新規ドキュメント `docs/SRLA_PROMPTS_AND_API.md` を参照してください。

### 3.2 データベース格納戦略
1冊の書籍に対し、「1つのRDBレコード」と「複数のQdrantポイント」を生成する **1-to-N** 構成とする。

*   **MySQL**: 生成されたJSON配列をそのまま `description_json` カラムに保存（表示・参照用）。
*   **Qdrant**: JSON配列の要素数分（通常3つ）のPointを作成。
    *   **Vector**: 各テキストをGemini-Embedding-001でベクトル化。
    *   **Payload**: 共通の `book_id` を持たせ、検索時に紐付け可能にする。

---

## 4. 機能要件：検索と推薦 (Runtime Phase)

### 4.1 クエリ解析
ユーザー入力をGemini 3 Proで解析し、自然言語をそのままベクトル化するのではなく、「Semantic Search Query（検索用キーワード）」と「Metadata Filters（価格の上限、除外条件等）」に分解する。出力はJSON形式で `search_query` (string) と `max_price` (int) などの構造化データを返す。

### 4.2 ハイブリッド検索 & 集約 (Aggregation)
Qdrantに対して検索を行うが、Embeddingしたベクトルだけでなく、抽出したメタデータを用いた「Payload Filter」を同時に適用する。1冊の本から複数のチャンクがヒットする可能性があるため、集約ロジックを実装する。

1.  **検索実行**: EmbeddingしたクエリでQdrantを検索（Limit=20程度）。同時にPayload Filter（例: `price <= max_price`）を適用。
2.  **グルーピング (Deduplication)**:
    *   取得したPointのPayloadにある `book_id` で結果をグルーピングする。
    *   **スコア採用基準**: 同一書籍のチャンクが複数ヒットした場合、**最も高いスコア（Max Score）**を採用する。
        *   *例*: 「Javaの絵本」の『概要チャンク(Score 0.8)』と『技術チャンク(Score 0.6)』がヒットしたら、この書籍のスコアは0.8とする。
3.  **メタデータ取得**: 上位に残ったユニークな `book_id` に基づき、MySQLから書誌情報（価格、タイトル）と生成済みDescriptionを取得。

### 4.3 最終回答生成
*   集約された上位書籍候補（Top K）の情報をGemini 3 Proに渡す。
*   **Reasoning**: ヒットしたチャンクの種類（技術面でヒットしたのか、概要でヒットしたのか）を考慮し、推薦理由を生成する。

---

## 5. データベース設計

### 5.1 MySQL Schema (`books`)
```sql
CREATE TABLE books (
    id INT PRIMARY KEY,              -- アプリケーション上のID
    title VARCHAR(255) NOT NULL,
    author VARCHAR(255),
    publisher VARCHAR(255),
    price INT,
    isbn VARCHAR(20),
    description_summary TEXT,        -- 生成された "Summary" を保存
    description_technical TEXT,      -- 生成された "Technical" を保存
    description_usecase TEXT,        -- 生成された "Use-case" を保存
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

### 5.2 Qdrant Collection (`books_knowledge`)
*   **Point ID**: UUID (書籍IDとは独立させる。書籍IDはPayloadに入れる)
*   **Vector Config**: Size 768, Distance Cosine
*   **Payload Schema**:
    ```json
    {
      "book_id": 6,          // MySQLのID (Filter/Grouping用)
      "chunk_type": "technical", // "summary", "technical", "usecase"
      "content_text": "...", // 検索ヒット時のコンテキスト確認用
      "price": 2730          // フィルタリング用
    }
    ```

---

## 6. API インターフェース (Go)

### `POST /api/v1/recommend`

**Request:**
```json
{
  "query": "Androidアプリ作りたいからJavaの基礎固めたい。安いやつで。",
  "user_context": "大学生、プログラミング初学者"
}
```

**Response:**
```json
{
  "status": "success",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 9,
      "title": "Javaの絵本 増補改訂版",
      "price": 1659,
      "matched_aspect": "summary", // どの側面が検索にヒットしたか（デバッグ/UI表示用）
      "reason": "「絵本」という名の通りイメージで理解しやすく、Android開発に必要なJavaの基礎概念（クラス・オブジェクト）を直感的に学べます。価格も1659円と条件に合致します。"
    },
    {
      "rank": 2,
      "book_id": 6,
      "title": "初めてのJavaScript",
      "price": 2730,
      "matched_aspect": "technical",
      "reason": "Javaとは異なりますが、Androidアプリ内でWebView等を使う場合に役立つ知識が含まれています..."
    }
  ]
}
```

---

## 7. 実装ステップとプロンプト設計

### Step 1: Description生成用プロンプト (Go実装内)
```go
// Prompt Engineering for Description Generation
systemPrompt := `
あなたは書籍データをRAGシステム用に最適化するデータエンジニアです。
入力された書籍情報を基に、以下の3つの側面（Aspect）について詳細な解説文を生成してください。
出力は必ず純粋なJSON配列（[]string）のみを行ってください。Markdown記法は不要です。

1. 【概要・ターゲット】: どのような本か、誰向けか。
2. 【技術詳細】: 具体的な技術用語、バージョン、重要なトピック。
3. 【メリット・応用】: 読者がこれを得て何を解決できるか。

入力:
タイトル: %s
著者: %s
`
```

### Step 2: 検索・集約ロジック (Go実装内)
```go
// 擬似コード: 検索後の重複排除処理
type ScoredBook struct {
    BookID int
    MaxScore float32
    MatchedChunk string
}

func aggregateResults(points []Point) []ScoredBook {
    bookMap := make(map[int]ScoredBook)
    
    for _, p := range points {
        bid := int(p.Payload["book_id"].(float64))
        score := p.Score
        
        if existing, ok := bookMap[bid]; ok {
            // 既に候補にある場合、スコアが高ければ更新 (Max Strategy)
            if score > existing.MaxScore {
                existing.MaxScore = score
                existing.MatchedChunk = p.Payload["content_text"].(string)
                bookMap[bid] = existing
            }
        } else {
            // 新規候補
            bookMap[bid] = ScoredBook{
                BookID: bid, 
                MaxScore: score, 
                MatchedChunk: p.Payload["content_text"].(string),
            }
        }
    }
    // Convert map to slice and sort by MaxScore...
    return sortedSlice
}
```

### Step 3: 最終回答生成
集約後のトップ3冊の情報をGemini 3 Proに渡し、ユーザーへの回答を生成させる。この際、`MatchedChunk`（検索で最も関連度が高かったテキスト）をプロンプトに強調して含めることで、説得力のある推薦文を生成させる。

---

## 8. 開発環境・Docker構成

`docker-compose.yml` は変更なしだが、Qdrantのボリューム永続化設定を推奨する。

```yaml
  qdrant:
    image: qdrant/qdrant:latest
    ports:
      - "6333:6333"
    volumes:
      - ./qdrant_storage:/qdrant/storage
```

### 注意事項
*   **Gemini 3 Proのコスト管理**: 全書籍に対して3つのチャンクを生成するため、初期取り込み時にAPIコール数が増加する。バッチ処理でレートリミットを考慮した実装を行うこと（Goの `time.Sleep` や `rate.Limiter` を使用）。
*   **データ更新**: 書籍情報が更新された場合、Qdrant上の関連する3つのPointを削除してから再作成するロジックが必要（`book_id` フィルタでのDelete操作）。