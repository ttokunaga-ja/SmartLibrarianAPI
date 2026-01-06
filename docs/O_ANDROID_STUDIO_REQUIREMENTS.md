# Android Studio プロジェクト要件定義書 (Final Version 1.1)

**バージョン**: 1.1  
**作成日**: 2026年1月6日  
**改訂**: SRLA (Super-Intelligence Research & Logic Agent)  
**ステータス**: ✅ 実装準備完了 (Ready for Development)  
**対象**: Android書籍推薦アプリケーション

---

## 📋 目次

1. [プロジェクト概要](#1-プロジェクト概要)
2. [機能要件](#2-機能要件)
3. [非機能要件](#3-非機能要件)
4. [APIインターフェース仕様](#4-apiインターフェース仕様)
5. [データ構造定義](#5-データ構造定義)
6. [UI/UXデザイン要件](#6-uiuxデザイン要件)
7. [実装ガイドライン](#7-実装ガイドライン)
8. [テスト戦略](#8-テスト戦略)
9. [開発環境と接続設定](#9-開発環境と接続設定)
10. [プロジェクト構成](#10-プロジェクト構成)

---

## 1. プロジェクト概要

### プロジェクト名
**SA Programming Exercises API - Android クライアント**

### プロジェクト説明
ローカル環境のDockerコンテナ（ポート9090）で動作するREST APIサーバーに対して、Androidクライアントから自然言語で書籍検索リクエストを送信し、AIが生成した推薦文付きの書籍情報を取得・表示するアプリケーション。

### 目的
- ユーザーが自然言語（日本語）で技術書籍を検索可能にする。
- Gemini APIを活用した高精度の書籍推薦を提供する。
- Androidプラットフォームにおけるモダンなアーキテクチャ（MVVM, Hilt, Room, Coroutines）の実践。
- エミュレーターおよび実機からのローカルサーバー接続を確立する。

### ターゲットユーザー
- プログラミング書籍を探す学生・開発者
- 特定の技術トピックに関連する書籍を検索したい専門家

---

## 2. 機能要件

### FR-001: 書籍検索機能
- **入力**: ユーザーがテキストフィールドに自然言語クエリを入力（例：「並行処理のデザインパターン」）。
- **実行**: 「検索」ボタンタップでAPIリクエスト送信。
- **フィードバック**: サーバー処理中（約3-5秒）は円形プログレッスバーを表示。
- **制約**: 10秒のタイムアウトを設定。

### FR-002: 検索結果表示機能
- **表示形式**: RecyclerViewによるリスト表示（最大5件）。
- **表示項目**: ランク、タイトル、著者、価格（¥）、関連度スコア（%）、推薦文（折り畳み）。
- **ソート**: 関連度スコアの降順。

### FR-003: 推薦文表示機能
- **初期状態**: 推薦文は省略表示（1行程度）。
- **展開**: 「▶ 推薦文を表示」タップで全量表示。
- **レイアウト**: 日本語の可読性を高めるため、両端揃え（Justification）を適用。

### FR-004: 書籍詳細表示機能
- **遷移**: リストアイテムタップで詳細画面へ遷移。
- **表示項目**:
  - 書籍ID (Book ID)
  - タイトル、著者、出版社、ISBN、価格、関連度、マッチ側面。
  - **完全な推薦文**（スクロール可能）。
- **アクション**:
  - **Amazonで購入**: ISBNに基づき生成されたリンクを開く。
    - URL形式: `https://www.amazon.co.jp/s?k={ISBN}`
    - 理由: ISBN-13をそのまま利用でき、紙・電子の両方が検索結果に出るためユーザー利便性が高い。

### FR-005: 検索履歴機能
- **保存**: 直近20件のクエリをローカルDBまたはSharedPreferencesに保存。
- **再利用**: 検索画面の履歴リストからタップで再検索。
- **削除**: 個別削除および全削除機能。

### FR-006: お気に入り機能
- **登録/解除**: 詳細画面またはリスト上の☆ボタンで切り替え。
- **永続化**: Room Databaseに書籍情報の全カラムを保存（オフライン閲覧可能）。
- **一覧**: お気に入りタブで一覧表示。

### FR-007: エラーハンドリング
- **ネットワークエラー**: 「サーバーに接続できません」
- **タイムアウト**: 「応答がありません」
- **結果ゼロ**: 「該当する書籍が見つかりませんでした」
- **入力エラー**: 「検索ワードを入力してください」

---

## 3. 非機能要件

### NFR-001: 接続性
- **ローカル接続**: Android Emulator (`10.0.2.2`) および 実機 (`adb reverse` または LAN IP) からの接続をサポート。
- **Cleartext Traffic**: 開発環境（HTTP）での通信を許可。

### NFR-002: パフォーマンス
- **UIブロック回避**: すべてのI/O操作（ネットワーク、DB）は `Dispatchers.IO` で実行。
- **画像/リスト**: 画像がある場合はCoil/Glideを使用（本件はテキスト主体だが拡張性を考慮）。

### NFR-003: 互換性
- **Min SDK**: API 28 (Android 9.0)
- **Target SDK**: API 35 (Android 15)
- **言語**: Kotlin (完全準拠)

---

## 4. APIインターフェース仕様

### 接続エンドポイント

**Base URL の切り替えロジック**:
- **Emulator**: `http://10.0.2.2:9090/api/v1/`
- **Physical Device**: `http://<PC_IP>:9090/api/v1/` (または `adb reverse` 使用時は `localhost`)

### POST /recommend
**リクエスト**:
```json
{
  "query": "分散システム アルゴリズム"
}
```

**レスポンス (200 OK)**:
```json
{
  "status": "success",
  "recommendations": [
    {
      "rank": 1,
      "book_id": 101,
      "title": "分散システム原理",
      "author": "Tanenbaum",
      "price": 4200,
      "isbn": "9784123456789",
      "matched_aspect": "theoretical",
      "relevance_score": 0.85,
      "reason": "この書籍は分散アルゴリズムの基礎を..."
    }
  ],
  "count": 1
}
```

---

## 5. データ構造定義

### Kotlin Data Classes

```kotlin
// レスポンスモデル
data class BookRecommendation(
    val rank: Int,
    @SerializedName("book_id") val bookId: Int, // JSONフィールド名とのマッピング
    val title: String,
    val author: String,
    val price: Int,
    val isbn: String,
    @SerializedName("matched_aspect") val matchedAspect: String,
    @SerializedName("relevance_score") val relevanceScore: Double,
    val reason: String
) {
    // Amazon検索URL生成メソッド
    fun getAmazonUrl(): String = "https://www.amazon.co.jp/s?k=$isbn"
}

// Room Entity (お気に入り保存用)
@Entity(tableName = "saved_books")
data class SavedBookEntity(
    @PrimaryKey val bookId: Int,
    val title: String,
    val author: String,
    val price: Int,
    val isbn: String,
    val reason: String,
    val savedAt: Long = System.currentTimeMillis()
)
```

---

## 6. UI/UXデザイン要件

### 画面構成イメージ

**1. 検索画面 (Home)**
```
[ AppBar: 書籍検索AI ]
----------------------------------
[ 🔍 "マイクロサービス設計"      ] -> Input
[     検  索 (Button)          ]
----------------------------------
( プログレスバー: 🌀 )
----------------------------------
リストアイテム:
  [1] モノリスからマイクロサービスへ
      O'Reilly / ¥3,400
      関連度: 92%
      "本書は移行戦略について..."
      [詳細を見る]  [☆]
```

**2. 詳細画面 (Detail)**
```
[ < 戻る    詳細情報      ☆ 保存 ]
----------------------------------
Title:  モノリスからマイクロサービスへ
Author: Sam Newman
Price:  ¥3,400
ISBN:   978-4-87311-xxx-x
----------------------------------
【AI推薦文】
 本書は、既存のモノリシックなシステムを
 どのように分割し、マイクロサービスへ
 移行するかを... (スクロール可能)
----------------------------------
[  Amazonで見る (Browser起動)  ]
```

### UI実装の技術的要件
- **推薦文**: `TextView` に `android:justificationMode="inter_word"` (API 26+) を適用し、日本語の右端を揃える。
- **入力欄**: `android:imeOptions="actionSearch"` を設定し、ソフトキーボードのエンターで検索を実行させる。

---

## 7. 実装ガイドライン

### 推奨ライブラリ構成 (build.gradle.kts)
最新のビルドパフォーマンスを確保するため、**KSP (Kotlin Symbol Processing)** を使用します。

```kotlin
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("com.google.devtools.ksp") // KAPTの代わりにKSPを使用
    id("com.google.dagger.hilt.android")
}

dependencies {
    // HTTP Client
    implementation("com.squareup.retrofit2:retrofit:2.11.0")
    implementation("com.squareup.retrofit2:converter-gson:2.11.0")
    implementation("com.squareup.okhttp3:logging-interceptor:4.12.0")

    // UI & Architecture
    implementation("androidx.lifecycle:lifecycle-viewmodel-ktx:2.7.0")
    implementation("androidx.activity:activity-ktx:1.8.2")
    implementation("androidx.fragment:fragment-ktx:1.6.2")
    implementation("com.google.android.material:material:1.11.0")

    // Database (Room) with KSP
    implementation("androidx.room:room-runtime:2.6.1")
    implementation("androidx.room:room-ktx:2.6.1")
    ksp("androidx.room:room-compiler:2.6.1")

    // DI (Hilt) with KSP
    implementation("com.google.dagger:hilt-android:2.51")
    ksp("com.google.dagger:hilt-compiler:2.51")
    
    // Utils
    implementation("com.jakewharton.timber:timber:5.0.1")
}
```

### ネットワークモジュール実装例 (NetworkModule.kt)
開発環境（Emulator）と本番環境の切り替え。

```kotlin
@Module
@InstallIn(SingletonComponent::class)
object NetworkModule {
    @Provides
    fun provideBaseUrl(): String {
        // Emulatorからは 10.0.2.2 がホストPCを指す
        return if (BuildConfig.DEBUG) "http://10.0.2.2:9090/" 
               else "https://api.production.com/"
    }

    @Provides
    fun provideOkHttpClient(): OkHttpClient {
        return OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            // デバッグ時のみログ出力
            .addInterceptor(HttpLoggingInterceptor().apply {
                level = HttpLoggingInterceptor.Level.BODY
            })
            .build()
    }
}
```

### マニフェスト設定 (Security)
ローカルサーバー(HTTP)への接続を許可するため、以下を記述。
```xml
<application
    android:usesCleartextTraffic="true"
    ...>
```

---

## 8. テスト戦略

- **Unit Test**: ViewModel, Repository, データ変換ロジック（Amazon URL生成など）をJUnit4/5でテスト。
- **Integration Test**: APIレスポンスのパース処理、Room DBへのRead/Write。
- **Manual Test**:
  - エミュレーターからの接続確認。
  - ネットワーク切断時のエラー表示確認。
  - Amazonリンク遷移確認。

---

## 9. 開発環境と接続設定

### サーバー側 (前提)
- ポート: `9090`
- バインド: `0.0.0.0` (localhostのみでなく、外部からの接続を受け付ける設定)

### Androidクライアント側

#### パターンA: Android Emulatorを使用
- **接続先**: `http://10.0.2.2:9090`
- **設定**: 何も追加設定は不要（`usesCleartextTraffic="true"`のみ）。

#### パターンB: 実機 (USBデバッグ) を使用
- **接続先**: `http://localhost:9090`
- **追加手順**: ターミナルで以下を実行し、ポート転送を行う。
  ```bash
  adb reverse tcp:9090 tcp:9090
  ```

---

## 10. プロジェクト構成

### ディレクトリ構造 (Clean Architecture推奨)
```
com.example.bookrecommend
├── data
│   ├── api          # Retrofit Interface, DTOs
│   ├── db           # Room Entity, DAO, Database
│   └── repository   # Repository Implementation
├── di               # Hilt Modules (Network, Database)
├── domain
│   ├── model        # App内部で使用するデータモデル
│   └── repository   # Repository Interface
├── ui
│   ├── common       # アダプター, ユーティリティ
│   ├── search       # SearchFragment, SearchViewModel
│   ├── detail       # DetailFragment, DetailViewModel
│   └── favorite     # FavoriteFragment
└── MainActivity.kt
```

### マイルストーン
1.  **Project Setup**: Gradle設定、Hilt/Room導入、Git初期化。
2.  **Network Layer**: API定義、通信確認（Logcatでレスポンス確認）。
3.  **UI Implementation**: レイアウト作成、RecyclerView実装。
4.  **Logic Integration**: ViewModelとRepositoryの結合。
5.  **Local Storage**: お気に入り機能の実装。
6.  **Refinement**: エラー処理、UI調整、テスト。