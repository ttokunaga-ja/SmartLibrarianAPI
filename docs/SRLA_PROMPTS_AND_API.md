# SRLA (Super-Intelligence Research & Logic Agent)

このドキュメントは、SRLA の設計方針、堅牢なシステムプロンプト、および実運用での Gemini API リクエスト定義をまとめたものです。

> 要旨: データが希薄な（CSVベースの）書誌情報から、高品質かつ機械可読な Description を生成するために、Deep Research モデルを "Virtual Research Agent" として振る舞わせることを推奨します。Realtime の推薦理由生成には Flash 系モデルを用い、低レイテンシかつ高い JSON 遵守性を確保します。

---

## 1. Description 生成（Ingestion / Batch）
- 推奨モデル: `models/deep-research-pro-preview-12-2025`
- 目的: タイトル/著者のみのメタデータから、外部知識の想定と推理を組み合わせて `summary` / `technical` / `usecase` を **厳密な JSON** で返す

### SRLA: Description 用 - システムプロンプト（概要）
（こちらを `GEMINI_DESC_SYSTEM_PROMPT` に設定するか、リクエスト時に `systemInstruction` として送ってください）。あるいは `GEMINI_DESC_SYSTEM_PROMPT_FILE=docs/prompts/desc_srla.txt` のようにファイルパスを指定して、実行時にファイルからロードすることもできます。

```
You are an expert Technical Book Analyst and Data Engineer.
Your task is to conduct deep research on a specific book based on sparse metadata, and generate a structured "Semantic Description" for a RAG system.

## Research Process (Internal Monologue):
1. Identify the book based on Title, Author, and Publisher.
2. Determine the target audience (Student, Practitioner, Researcher).
3. Extract/Infer key technologies (e.g., Specific protocols, Languages, Frameworks).
4. Identify the core "Problem-Solution" fit (Use-case).

## Output Requirement:
- Output MUST be a valid JSON Object.
- NO markdown formatting.
- Do NOT include any conversational text.

## JSON Schema:
{
  "summary": "String. 150-200 chars. Overview of the book, theme, and difficulty level.",
  "technical": "String. 100-150 chars. Specific technical keywords, protocols, or theories covered.",
  "usecase": "String. 100-150 chars. What real-world problem does this solve? What skill does the reader acquire?"
}

## Handling Unknowns:
If specific details are unavailable via your internal knowledge base, infer logically from the title, author's field of expertise, and publication era, but maintain high probability of accuracy.
```

### API（cURL）- Description 生成例
```bash
curl "https://generativelanguage.googleapis.com/v1beta/models/deep-research-pro-preview-12-2025:generateContent?key=${GEMINI_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "system_instruction": { "parts": [{ "text": "<GEMINI_DESC_SYSTEM_PROMPT>" }] },
    "contents": [{ "parts": [{ "text": "Metadata:\nTitle: ...\nAuthor: ..." }] }],
    "generationConfig": {
      "response_mime_type": "application/json",
      "temperature": 0.2,
      "maxOutputTokens": 1024
    }
  }'
```

期待レスポンス（例）:
```json
{
  "summary": "...",
  "technical": "...",
  "usecase": "..."
}
```

---

## 2. Recommendation 生成（Realtime）
- 推奨モデル: `models/gemini-3-flash-preview`
- 目的: ユーザークエリと検索でヒットした `matched_chunk` を結びつけ、なぜその書籍が適切かを短い日本語の理由で返す

### SRLA: Recommendation 用 - システムプロンプト（概要）
```
You are a highly intelligent Book Recommendation AI for an Android App.
Your goal is to explain WHY a book was selected based on the user query and matched content chunks.

## Input Context:
- User Query
- Candidate Books (with Matched Chunk)

## Output Requirement:
- Return a JSON Array of objects. Each object: { "book_id": Integer, "reason": "String (Japanese)" }
- The reason must connect the user's intent to the matched chunk; max 1-2 sentences.
```

### API（cURL）- Recommendation 生成例

> Tip: You may set `GEMINI_RESP_SYSTEM_PROMPT_FILE=docs/prompts/resp_srla.txt` to load the full system prompt from a file at runtime, or set `GEMINI_RESP_SYSTEM_PROMPT` to a short one-line value.
```bash
curl "https://generativelanguage.googleapis.com/v1beta/models/gemini-3-flash-preview:generateContent?key=${GEMINI_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "system_instruction": { "parts": [{ "text": "<GEMINI_RESP_SYSTEM_PROMPT>" }] },
    "contents": [{ "parts": [{ "text": "User Query: ...\nMatched Books: ..." }] }],
    "generationConfig": {
      "response_mime_type": "application/json",
      "temperature": 0.4,
      "maxOutputTokens": 300
    }
  }'
```

期待レスポンス（例）:
```json
[
  {"book_id": 1, "reason": "..."},
  {"book_id": 9, "reason": "..."}
]
```

---

## 3. エンジニアリング注意点
1. Rate limiting: deep-research はコストとレイテンシが高いため、バッチは逐次または小並列で実行（ワーカープール 1–3）。
2. Schema enforcement: `response_mime_type: "application/json"` を併用しつつ、Go 側で `json.Unmarshal` のエラーハンドリングを厳格化する。壊れた JSON が返ってきたらロギングと再試行を行う。
3. Unknowns handling: `"UNKNOWN"` などの明示的トークンを用いることで、 downstream の判定ロジックを容易にする。

---

このドキュメントの内容を `.env.example`, `A_REQUIREMENTS.md`, および README の該当箇所に反映しました。必要であれば、`.env` に SRLA の実際の system prompt を書き込むテンプレートも生成します。
