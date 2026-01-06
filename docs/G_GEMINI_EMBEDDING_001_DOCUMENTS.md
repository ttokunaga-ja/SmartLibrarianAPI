### エグゼクティブサマリー
*   **モデルの位置づけ**: `gemini-embedding-001` は、従来の `text-embedding-004` 等を上回る性能を持つ最新の埋め込みモデルです（2025年中盤にGA）。
*   **費用**: **Google AI Studio**経由であれば**無料**で利用可能です（ただし学習データとして利用される可能性あり）。商用・大規模利用（**Vertex AI**）は従量課金（$0.15 / 100万トークン）です。
*   **最大の特徴**: **MRL (Matryoshka Representation Learning)** 技術を採用しており、精度を維持したまま次元数を圧縮（例: 3072次元→768次元）してコストと検索速度を最適化できます。

---

### 1. 料金体系と無料枠 (2026年1月現在)

GoogleのGemini APIは「開発者向けの**Google AI Studio**」と「企業向けの**Vertex AI**」の2つの入り口があり、料金体系が異なります。

| 項目 | **Google AI Studio (個人・開発者向け)** | **Vertex AI (企業・本番環境向け)** |
| :--- | :--- | :--- |
| **料金** | **完全無料** (Free Tier) | **従量課金** (Pay-as-you-go) |
| **単価** | $0 | **$0.15** / 100万トークン (Input) |
| **制限** | レート制限あり (例: 1,500 RPM 等)<br>※頻繁に緩和・変更されます | 割り当て(Quota)の上限が高い<br>エンタープライズ級のSLA |
| **データプライバシー** | 入出力データが**Googleのモデル改善に使用される可能性あり** | データは**学習に使用されない** (保証あり) |
| **推奨ユースケース** | プロトタイピング、個人開発、検証 | 本番運用、機密データ取扱、大規模処理 |

> **注意**: 以前のモデル `embedding-001` (PaLMベース) は廃止または非推奨化が進んでいます。コード内では必ず最新の `models/gemini-embedding-001` または `models/text-embedding-004` を指定してください。

---

### 2. APIキーの取得方法 (Google AI Studio)

最も手軽に無料枠を利用するための手順です。

1.  **Google AI Studioにアクセス**
    *   URL: [aistudio.google.com](https://aistudio.google.com/) にアクセスし、Googleアカウントでログインします。
2.  **APIキーの作成**
    *   左上のメニューから「**Get API key**」をクリックします。
    *   「**Create API key**」をクリックします。
    *   「Create API key in new project」（新しいプロジェクトで作成）を選択すると、即座にキー（`AIza`から始まる文字列）が発行されます。
3.  **キーの保存**
    *   キーは一度しか表示されない場合があるため、安全な場所にコピーしてください。

---

### 3. Pythonでの使用方法 (最新SDK)

Googleは2025年頃よりSDKを刷新しつつありますが、現在最も安定して利用できる `google-generativeai` ライブラリを使用したコード例を示します。

#### 手順1: ライブラリのインストール
```bash
pip install -U google-generativeai
```

#### 手順2: 埋め込み（Embedding）の生成コード
`gemini-embedding-001` の最大の特徴である「次元数指定（`output_dimensionality`）」を含めた実装例です。

```python
import google.generativeai as genai
import os

# 1. APIキーの設定
# 環境変数から読み込むか、直接文字列で指定します（直接指定はテスト時のみ推奨）
os.environ["GOOGLE_API_KEY"] = "あなたのAPIキーをここに貼り付け"
genai.configure(api_key=os.environ["GOOGLE_API_KEY"])

# 2. 埋め込みの実行
text_to_embed = "Gemini APIを使ってベクトル検索を実装する方法"

result = genai.embed_content(
    model="models/gemini-embedding-001", # 最新モデルを指定
    content=text_to_embed,
    task_type="retrieval_document", # 用途: 検索対象のドキュメント (他: retrieval_query, classification など)
    output_dimensionality=768       # 【重要】MRL機能: 3072次元(デフォルト)を768次元に圧縮してコスト削減可能
)

# 3. 結果の確認
embedding_vector = result['embedding']
print(f"ベクトル次元数: {len(embedding_vector)}") # -> 768
print(f"ベクトルデータ（先頭5つ）: {embedding_vector[:5]}")

# 複数のテキストを一度に埋め込む場合
batch_result = genai.embed_content(
    model="models/gemini-embedding-001",
    content=[
        "猫はかわいい動物です。",
        "犬は忠実な動物です。"
    ],
    task_type="retrieval_document"
)

for i, vec in enumerate(batch_result['embedding']):
    print(f"文{i+1}のベクトル次元数: {len(vec)}")
```

### 4. 技術的な重要ポイント (Logical Deep Dive)

*   **Matryoshka Representation Learning (MRL)**:
    *   `gemini-embedding-001` は「マトリョーシカ学習」に対応しています。これは、ベクトルの先頭部分だけを取り出しても意味的な情報が維持される技術です。
    *   **メリット**: デフォルトの3072次元では保存コストや検索（ベクトルDB）のメモリ消費が大きい場合、API側で `output_dimensionality=768` や `1024` を指定することで、精度をほとんど落とさずにサイズを1/3〜1/4に圧縮できます。
*   **Task Type (タスクタイプ)**:
    *   `task_type` 引数は必須ではありませんが、指定することで精度が向上します。
    *   `retrieval_query`: ユーザーが検索窓に入力する「質問」側。
    *   `retrieval_document`: データベースに保存される「回答・ドキュメント」側。
    *   非対称検索（質問 vs ドキュメント）を行う場合は、この使い分けが重要です。

### 結論
無料で試すなら **Google AI Studio** でAPIキーを取得し、モデル名に `models/gemini-embedding-001` を指定して利用するのが最適解です。特に次元圧縮機能を利用することで、将来的なベクトルデータベースのコストも抑えることができます。