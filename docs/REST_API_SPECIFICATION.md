# REST API Book Recommendation System - 実装仕様書

## 概要

このシステムは、AndroidStudioなどのクライアントアプリケーションから自然言語での書籍検索クエリを受け取り、AIが生成した推薦文と共に関連書籍情報を返すREST APIサーバーです。

## システム構成

```
┌─────────────────────────────────────────────────────────────┐
│                    AndroidStudio Client                      │
│                  (Java / Kotlin Application)                │
└────────────────────────┬────────────────────────────────────┘
                         │ HTTP POST (JSON)
                         ▼
┌─────────────────────────────────────────────────────────────┐
│              REST API Server (Go + Echo)                     │
│  POST /api/v1/recommend                                     │
└────────┬────────────────────┬──────────────────────┬────────┘
         │                    │                      │
         ▼                    ▼                      ▼
   ┌──────────────┐  ┌──────────────┐  ┌──────────────────┐
   │ Gemini API   │  │   MySQL DB   │  │  Qdrant Vector   │
   │  (2-Stage    │  │   (348本)    │  │   Database       │
   │   RAG)       │  └──────────────┘  └──────────────────┘
   └──────────────┘
```

## APIエンドポイント

### POST /api/v1/recommend

書籍推薦リクエストを処理するメインエンドポイント

**ベースURL:** `http://localhost:9090`

**リクエストヘッダー:**
```
Content-Type: application/json
```

**リクエストボディ:**
```json
{
  "query": "グループウェア Web協調作業支援"
}
```

**レスポンスボディ (成功時):**
```json
{
  "status": "success",
  "query": "グループウェア Web協調作業支援",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 4,
      "title": "CSCWとグループウェア―協創メディアとしてのコンピュータ",
      "author": "石井 裕",
      "price": 2548,
      "isbn": "427407787X",
      "matched_aspect": "technical",
      "relevance_score": 0.6904405,
      "reason": "この書籍は、グループウェアの設計原理と協調メディアのアーキテクチャを網羅しており..."
    }
  ],
  "count": 5
}
```

**ステータスコード:**
- `200 OK` - リクエスト成功
- `400 Bad Request` - 無効なリクエスト
- `500 Internal Server Error` - サーバーエラー

## データ構造

### Book Information (レスポンスに含まれる情報)

| フィールド | 型 | 説明 |
|-----------|-----|------|
| rank | integer | 推薦順位（1-5） |
| book_id | integer | 書籍ID (MySQL) |
| title | string | 書籍タイトル |
| author | string | 著者名 |
| price | integer | 価格 (円) |
| isbn | string | ISBN |
| matched_aspect | string | マッチした側面 (summary/technical/usecase) |
| relevance_score | float | 関連度スコア (0.0-1.0) |
| reason | string | LLMが生成した推薦文（日本語） |

## 処理フロー

### 1. リクエスト受信
```
クライアント → REST API: POST /api/v1/recommend
             {"query": "自然言語クエリ"}
```

### 2. Stage 1: クエリ解析
```
Gemini 2.5 Flash API
- 入力: 自然言語クエリ
- 出力: 
  {
    "search_query": "最適化されたキーワード",
    "filters": {
      "max_price": 3000,           // オプション
      "target_level": "beginner",  // オプション
      "excluded_keywords": [],     // オプション
      "is_introductory_focused": true
    }
  }
```

### 3. Stage 2: ベクトル検索
```
Qdrant Vector Database
- 入力: search_query（Gemini Embedding-001で埋め込み）
- フィルター: max_price, target_level等
- 出力: 関連度スコア付き書籍リスト（最大5件）
```

### 4. Stage 3: 推薦文生成
```
Gemini 3 Flash Preview API
- 入力: ユーザークエリ + マッチした書籍情報
- 出力: 各書籍に対する日本語推薦文
```

### 5. レスポンス返却
```
REST API → クライアント: JSON形式で結果を返却
```

## 環境変数設定

```dotenv
# Gemini API設定
GEMINI_API_KEY=YOUR_API_KEY
GEMINI_ANALYSIS_MODEL=models/gemini-2.5-flash
GEMINI_RESPONSE_MODEL=models/gemini-2.5-flash
GEMINI_EMBEDDING_MODEL=models/gemini-embedding-001

# データベース設定
DB_HOST=127.0.0.1
DB_PORT=3306
DB_USER=bookuser
DB_PASSWORD=bookpass
DB_NAME=book_db

# Qdrant設定
QDRANT_HOST=127.0.0.1
QDRANT_PORT=6333

# サーバー設定
SERVER_PORT=9090

# プロンプト設定
PROMPT_STAGE1_PATH=docs/prompts/stage1_query_analyzer.txt
PROMPT_STAGE2_PATH=docs/prompts/stage2_recommendation_engine.txt

# LLM設定
USE_MOCK_LLM=false
```

## クライアント実装例

### Kotlin (Android)

```kotlin
import kotlinx.coroutines.GlobalScope
import kotlinx.coroutines.launch
import okhttp3.*
import okhttp3.MediaType.Companion.toMediaType
import org.json.JSONObject

fun searchBooks(query: String) {
    val client = OkHttpClient()
    val jsonBody = JSONObject().apply {
        put("query", query)
    }
    
    val mediaType = "application/json; charset=utf-8".toMediaType()
    val requestBody = RequestBody.create(mediaType, jsonBody.toString())
    
    val request = Request.Builder()
        .url("http://YOUR_SERVER:9090/api/v1/recommend")
        .post(requestBody)
        .build()
    
    GlobalScope.launch {
        client.newCall(request).execute().use { response ->
            if (response.isSuccessful) {
                val responseBody = response.body?.string()
                val json = JSONObject(responseBody)
                val recommendations = json.getJSONArray("recommendations")
                
                // UI更新
                for (i in 0 until recommendations.length()) {
                    val book = recommendations.getJSONObject(i)
                    println("${book.getInt("rank")}. ${book.getString("title")}")
                    println("著者: ${book.getString("author")}")
                    println("価格: ¥${book.getInt("price")}")
                    println("推薦文: ${book.getString("reason")}\n")
                }
            }
        }
    }
}
```

### Java

```java
import java.net.HttpURLConnection;
import java.net.URL;
import java.io.OutputStream;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import org.json.JSONObject;
import org.json.JSONArray;

public void searchBooks(String query) throws Exception {
    URL url = new URL("http://YOUR_SERVER:9090/api/v1/recommend");
    HttpURLConnection conn = (HttpURLConnection) url.openConnection();
    
    conn.setRequestMethod("POST");
    conn.setRequestProperty("Content-Type", "application/json");
    conn.setDoOutput(true);
    
    JSONObject jsonBody = new JSONObject();
    jsonBody.put("query", query);
    
    try (OutputStream os = conn.getOutputStream()) {
        os.write(jsonBody.toString().getBytes("utf-8"));
    }
    
    int responseCode = conn.getResponseCode();
    if (responseCode == HttpURLConnection.HTTP_OK) {
        BufferedReader reader = new BufferedReader(
            new InputStreamReader(conn.getInputStream()));
        String line;
        StringBuilder response = new StringBuilder();
        while ((line = reader.readLine()) != null) {
            response.append(line);
        }
        
        JSONObject json = new JSONObject(response.toString());
        JSONArray recommendations = json.getJSONArray("recommendations");
        
        for (int i = 0; i < recommendations.length(); i++) {
            JSONObject book = recommendations.getJSONObject(i);
            System.out.println(book.getInt("rank") + ". " + book.getString("title"));
            System.out.println("著者: " + book.getString("author"));
            System.out.println("価格: ¥" + book.getInt("price"));
            System.out.println("推薦文: " + book.getString("reason") + "\n");
        }
    }
}
```

## テストコマンド

### 基本クエリ
```bash
curl -X POST http://localhost:9090/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query":"グループウェア Web協調作業"}'
```

### 価格制限付きクエリ
```bash
curl -X POST http://localhost:9090/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query":"Web系プログラミング、予算3000円以内"}'
```

### 専門的な書籍検索
```bash
curl -X POST http://localhost:9090/api/v1/recommend \
  -H "Content-Type: application/json" \
  -d '{"query":"Java 3D グラフィックス"}'
```

## パフォーマンス仕様

| メトリクス | 値 |
|----------|-----|
| 平均応答時間 | 3-5秒 |
| トークン使用量/リクエスト | 500-1500 |
| 日次リクエスト制限 | 10,000 (Tier 1) |
| 同時接続数 | 無制限（ロードバランシング推奨） |
| 書籍データベースサイズ | 348冊 |

## トラブルシューティング

### 429 Too Many Requests
**原因:** API配額を超過  
**対応:** 
- リクエスト間隔を増やす
- キャッシング機構を実装
- バッチ処理を検討

### Connection Timeout
**原因:** MySQLまたはQdrantが起動していない  
**対応:**
```bash
docker-compose up -d mysql qdrant
```

### Empty Recommendations
**原因:** クエリが曖昧またはマッチする書籍がない  
**対応:**
- クエリを明確化
- 価格制限やレベル指定を削除して再試行

## セキュリティ考慮事項

1. **API キー管理**
   - 本番環境では環境変数で管理
   - コード内にハードコーディングしない

2. **入力バリデーション**
   - クエリ長の制限（推奨: 500文字以下）
   - XSS防止のためのサニタイズ

3. **レート制限**
   - IPごとのリクエスト制限を実装
   - DDoS対策

4. **SSL/TLS**
   - 本番環境ではHTTPSを使用

## スケーリング戦略

1. **キャッシング**
   - よくあるクエリのレスポンスをキャッシュ
   - Redis等を使用

2. **ロードバランシング**
   - 複数APIサーバーを実行
   - Nginxで負荷分散

3. **非同期処理**
   - 長時間のリクエストはキューイング
   - WebSocket対応

## ライセンス

このシステムはMITライセンスの下で公開されています。

---

**最終更新:** 2026年1月6日  
**バージョン:** 1.0.0  
**ステータス:** 本番環境対応可
