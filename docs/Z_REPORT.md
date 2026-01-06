# バックエンド（バッチ＋検索）設計ドキュメント

---

## B1) アーキテクチャ要約 ✅

**概要**
- バッチ（Ingest）：書誌データ取得 → LLMによるメタ情報・要約生成 → 埋め込み（ベクトル化）→ 永続化（MySQL + Qdrant）
- 問い合わせ：自然言語クエリ → クエリ分解（SQL条件抽出 + ベクトル検索対象抽出）→ MySQL絞込 → Qdrant類似検索 → スコア結合 → 推薦文生成（LLM）

**主要コンポーネント（責務・入出力）**
- **データ収集**：CSV/API → 正規化JSON
- **LLMエンリッチ**：要約/キーワード抽出 → augmented JSON
- **ベクトル化**：テキスト→ float[] ベクトル（フィールド指定）
- **永続化**：MySQL（metadata）・Qdrant（vectors, payload）
- **クエリ分解器**：自然言語→ `{sql_conditions, vector_targets}`
- **MySQL Retriever**：`sql_conditions`→候補行（IDs）
- **Qdrant Retriever**：query vector + vector_targets → 類似度スコア
- **Ranker**：スコア正規化・重み付け→上位K
- **Recommendation Generator**：候補＋文脈→最終推薦文

**監視 / ログ**:
- 監視（Prometheusスタイル）: 各コンポーネントでメトリクスを公開（例: `request_count_total`, `request_latency_seconds_bucket{component="api"}`, `qdrant_query_duration_seconds`, `mysql_query_duration_seconds`, `embedding_latency_seconds`）。アラートはエラー率・レイテンシ閾値で設定。
- ログ: 構造化JSONログ（`request_id`, `trace_id`, `component`, `severity`, `latencies`, `error`）を採用し、集中ログ収集（ELK/Loki）と相関分析を推奨。

---

## B2) クエリ分解アルゴリズム設計（ルール・例・抽出法） 🔍

**出力フォーマット（例）**
```
{
  "sql_conditions": [{"field":"year","op":">=","value":2018}, ...],
  "vector_targets": ["description","technical_keywords"]
}
```
※ デフォルト: `vector_targets` が抽出されない場合は `['description','summary']` を返す。

**分解ルール（例1〜5）
1) 年・数値条件 → SQL
   - 例: "2018以降" → `{"field":"year","op":">=","value":2018}`
   - 抽出（正規表現）例:
     - 年単体（比較・以降/以前）: `/([0-9]{4})\s*(以降|以後|以前|>=|<=|>|<)?/`
     - 範囲（例: "2010-2018"）: `/([0-9]{4})\s*[〜\-\–]\s*([0-9]{4})/`
   - 備考: 数値比較は記号（>=, <=, >, <）と日本語表現（以降/以前）を両方サポートする。
2) カテゴリ/ジャンル/タグ指定 → SQL
   - 例: "機械学習の本" → `{"field":"category","op":"=","value":"機械学習"}`
   - 抽出: `/(ジャンル|カテゴリ|分類):?\s*([\p{L}ー]+)/u` または NER（日本語はUnicode対応正規表現を推奨）
3) 明確な属性フィルタ（著者、出版社） → SQL
   - 例: "著者: 山田太郎" → `{"field":"author","op":"=","value":"山田太郎"}`
4) 類似性探索が有効な自然言語記述（目的、課題、要約）→ ベクトル
   - 例: "深層学習の入門書で実践的" → `"vector_targets":["description","summary"]`
   - 抽出: 意味役割ラベリング or keyphrase pattern
5) 構文的な除外/範囲条件（例："〜を除く"）→ SQL WHERE NOT
   - 抽出: `/(除く|除外|ではない)/`

**疑似コード（簡易）**
```
function decompose(query):
  sql_conditions = []
  vector_targets = []
  if match_year(query): add_sql(year)
  if match_author_or_tag(query): add_sql(field)
  if contains_goal_phrases(query) or length(query)>N: add_vector_target(["description","summary"])
  return {sql_conditions, vector_targets}
```

---

## B3) MySQL＋Qdrant結合ランキング（数式・疑似コード） ⚖️

**スコア合成（正規化）**
- 正規化（分母ゼロ対策）:
  - s_sql' = (s_sql - min_sql) / max(epsilon, (max_sql - min_sql))
  - s_qdrant' = (s_qdrant - min_q) / max(epsilon, (max_q - min_q))
  - ここで epsilon は小さな定数（例: 1e-9）。正規化後は [0,1] にクリップする。
- 合成式: S = α * s_sql' + β * s_qdrant'  (α + β = 1)
- 備考: s_sql は属性一致スコア（完全一致=1 部分一致=0.5 等）、 s_qdrant はコサイン類似度。将来的には Learning-to-Rank (LTR) を導入して、s_sql・s_qdrant・popularityなどを特徴とした学習ベースの順位付けに置換可能。

**疑似コード（補足）**
```
epsilon = 1e-9
for item in candidates:
  s_sql = compute_sql_score(item, sql_conditions)
  s_q = qdrant_score(item)
min_sql, max_sql = minmax_over_candidates(s_sql)
min_q, max_q = minmax_over_candidates(s_q)
s_sql_norm = (s_sql - min_sql) / max(epsilon, (max_sql - min_sql))
s_q_norm = (s_q - min_q) / max(epsilon, (max_q - min_q))
clip s_sql_norm, s_q_norm to [0,1]
S = alpha * s_sql_norm + beta * s_q_norm
return topK by S
```

**重み決定の経験的手順（3ステップ）**
1. 基本セット（α=0.5, β=0.5）でベースライン評価（nDCG, Precision@K）を算出
2. αを0→1でスイープして最適点を検索（グリッドサーチ）
3. クロスバリデーションで安定性を確認し、運用しきい値を決定

---

## B4) 評価設計（実験計画） 🧪

**指標**: Precision@K, Recall@K, nDCG@K, Mean Reciprocal Rank (MRR), レイテンシ（平均/95パーセンタイル）

**データセット**:
- 人手ラベリング済みクエリセット（1000〜3000問）と関連文献の正解集合
- 合成クエリ（属性中心、意味中心）を混在

**対照実験**:
- (A) SQL絞込のみ, (B) Qdrantのみ, (C) 結合（提案手法）
- 重みαの異なるバリエーション

**計測手順（想定スクリプト）**
1. 各クエリに対しシステムを実行、上位Kを取得（K=1,3,5,10）
2. 指標を計算し、各モデル・重みごとに集計
3. レイテンシを同時にログ

**CSV出力例（列名）**:
`query_id, query_text, query_type, timestamp, system, alpha, beta, K, precision@K, recall@K, nDCG@K, MRR, avg_latency_ms, p95_latency_ms`

**計測手順（想定スクリプト）**
1. 各クエリに対しシステムを実行、上位Kを取得（K=1,3,5,10）
2. 指標を計算し、各モデル・重みごとに集計
3. レイテンシを同時にログ（エンドツーエンド、及び MySQL / Qdrant / LLM 個別の処理時間）
4. モデル間の差の有意性を判定（対応のあるt検定またはブートストラップ）を実行し、p値と95%信頼区間を報告

---

## B5) バックエンド実装（技術説明・約400〜600字） ✍️

**バックエンド実装**
バッチ処理は外部ソースから書誌データを正規化してLLMで要約・キーワード抽出を行い、その後にエンコーダで`description`や`summary`等の重要テキストをベクトル化してQdrantへ保存、メタデータはMySQLに格納します。問い合わせ側ではまずクエリ分解器が年・カテゴリ・著者等の属性条件をSQLフィルタに変換し、同時に意味検索の対象フィールドを決定します。実行時はMySQLで高速に候補を絞り、Qdrantで類似度スコアを取得して正規化・重み付けで最終ランキングを決定、上位候補をLLMで根拠付きに要約して応答します。設計上、属性絞込をMySQLに任せることでQdrantへの検索コストを削減し精度を向上させ、コンポーネントはIDベースで疎結合にすることでエンコーダやLLMの交換やスケールアウトを容易にしました。性能面ではQdrant呼び出しの並列制御とMySQLのインデックス設計（年、カテゴリ、タグ）を重視し、レイテンシ監視とキャッシュ（人気クエリの結果や埋め込み）を導入します。セキュリティは入力のサニタイズ、権限のあるDBアクセス、LLMプロンプトでのインジェクション対策を実施し、個人情報は暗号化して保存します。

---

*作成日: 2026-01-06*