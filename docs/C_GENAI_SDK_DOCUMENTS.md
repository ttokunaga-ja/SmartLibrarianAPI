# Google GenAI Go SDK 実装ガイド (Official Reference)

CodingAgentへの指示:
現在発生しているハルシネーション（`google.golang.org/genai` の誤用やメソッドシグネチャの不一致）を解消するため、以下の**公式クライアントライブラリ**と**実装パターン**を厳守してください。REST APIを直接叩く必要はなく、公式SDKで完結できます。

## 1. 正しいパッケージ選定
API Key (`GEMINI_API_KEY`) を使用して Google AI Studio (Gemini API) にアクセスする場合、以下のパッケージを使用するのが正解です。Vertex AI用のSDKと混同しないようにしてください。

- **Module**: `github.com/google/generative-ai-go`
- **Import Path**: `github.com/google/generative-ai-go/genai`
- **Auth Option**: `google.golang.org/api/option`

### インストールコマンド
```bash
go get github.com/google/generative-ai-go/genai
go get google.golang.org/api/option
```

## 2. クライアント初期化 (Client Initialization)

```go
package llm

import (
    "context"
    "os"
    
    "github.com/google/generative-ai-go/genai"
    "google.golang.org/api/option"
)

type GeminiClient struct {
    client *genai.Client
}

func NewGeminiClient(ctx context.Context, apiKey string) (*GeminiClient, error) {
    client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
    if err != nil {
        return nil, err
    }
    return &GeminiClient{client: client}, nil
}

func (c *GeminiClient) Close() {
    c.client.Close()
}
```

## 3. テキスト生成 (Text Generation)
`GenerateContent` メソッドを使用します。入力は `genai.Text` 型でラップする必要があります。

```go
func (c *GeminiClient) GenerateText(ctx context.Context, prompt string) (string, error) {
    // モデル指定 (models/gemini-3-flash または models/gemini-3-pro)
    model := c.client.GenerativeModel(os.Getenv("GEMINI_MODEL_NAME")) 

    // 生成実行
    resp, err := model.GenerateContent(ctx, genai.Text(prompt))
    if err != nil {
        return "", err
    }

    // レスポンス解析
    if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
        return "", fmt.Errorf("empty response")
    }

    // パートごとの処理 (通常はTextパートが返る)
    var result string
    for _, part := range resp.Candidates[0].Content.Parts {
        if txt, ok := part.(genai.Text); ok {
            result += string(txt)
        }
    }
    return result, nil
}
```

## 4. JSONモード (Structured Output)
Phase 3, 4で必須となるJSON出力の強制方法です。`ResponseMIMEType` を設定します。

```go
func (c *GeminiClient) GenerateJSON(ctx context.Context, prompt string) (string, error) {
    // For SRLA: choose description or response model explicitly
    descModel := os.Getenv("GEMINI_DESC_MODEL_NAME")
    if descModel == "" {
        descModel = os.Getenv("GEMINI_MODEL_NAME")
    }

    model := c.client.GenerativeModel(descModel)

    // JSONモードの強制
    model.ResponseMIMEType = "application/json"

    // 必要に応じてSchema定義も可能だが、プロンプトでの指示+MIMETypeで十分なケースが多い

    resp, err := model.GenerateContent(ctx, genai.Text(prompt))
    if err != nil {
        return "", err
    }

    // 結果の抽出ロジックはGenerateTextと同様
    // ...
}
```

**Note:** SRLA 設計では、Description 生成には `GEMINI_DESC_MODEL_NAME`（例: `models/deep-research-pro-preview-12-2025`）を、推薦生成には `GEMINI_RESP_MODEL_NAME`（例: `models/gemini-3-flash-preview`）を明示的に使うことを推奨します。`response_mime_type: "application/json"` を API レベルで指定しつつ、プロンプト内で厳密な JSON スキーマを記載することで、ハルシネーションを抑えつつ堅牢なパースを実現できます。
func (c *GeminiClient) EmbedText(ctx context.Context, text string) ([]float32, error) {
    // Embeddingモデルの指定
    emModel := c.client.EmbeddingModel(os.Getenv("GEMINI_EMBEDDING_MODEL"))
    
    // ベクトル化実行
    res, err := emModel.EmbedContent(ctx, genai.Text(text))
    if err != nil {
        return nil, err
    }

    // []float32 を返す
    return res.Embedding.Values, nil
}

// バッチ処理 (Batch Embeddings)
func (c *GeminiClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
    emModel := c.client.EmbeddingModel(os.Getenv("GEMINI_EMBEDDING_MODEL"))
    batch := emModel.NewBatch()
    for _, t := range texts {
        batch.AddContent(genai.Text(t))
    }
    
    res, err := emModel.BatchEmbedContents(ctx, batch)
    if err != nil {
        return nil, err
    }
    
    var embeddings [][]float32
    for _, e := range res.Embeddings {
        embeddings = append(embeddings, e.Values)
    }
    return embeddings, nil
}
```