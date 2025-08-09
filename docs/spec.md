## koyo-doist 仕様書（CLI・Go）

この文書は、YouTubeの特定チャンネルの今後のライブ情報を取得し、ローカルに保存・更新し、Todoistへ同期するCLIツールの仕様を定義する。

### 目的（Goals）
- YouTube 指定チャンネルの「今後のライブ（upcoming）」を取得する
- 取得結果をファイルベースでローカル保存（新規作成・差分更新）
- ローカル保存したライブ情報を Todoist のタスクとして作成/更新（同期）
- 可能な限り Go 標準ライブラリで実装し、やむを得ず外部が必要な場合のみ最小限を採用

### 非目的（Non-Goals）
- フル機能のYouTubeクライアント（視聴、コメント操作など）は対象外
- 複数のタスク管理サービスの同時対応（本仕様はTodoistに限定）
- データベース（RDB/NoSQL）利用（本仕様はファイル保存前提）

---

## CLI インターフェース

バイナリ名: `koyo-doist`

コマンド概要（最低限）:
- `init` … 初期設定の作成
- `fetch` … YouTubeから「upcoming」配信を取得しローカル保存
- `pull` … fetch の後に Todoist へ同期まで一括実行（便利コマンド）
- `sync` … ローカル保存データとTodoistを同期
- `ls` … ローカル保存済みのライブ一覧を表示
- `show` … 指定ライブの詳細表示
- `doctor` … 設定/環境チェック

主な共通フラグ:
- `--config`（省略可）: 設定ファイルパス（既定: OS標準の設定ディレクトリ配下）
- `--data-dir`（省略可）: データ保存先（既定: `./data`）
- `--dry-run`（省略可）: 書き込み/API変更を行わず差分のみ出力
- `--verbose`（省略可）: 追加ログ

### サブコマンド詳細

1) `init`
- 入力: `--channel-id <YouTubeChannelID>`、`--todoist-project-id <ProjectID>`、`--todoist-label <label>`（任意）、`--timezone <IANA>`（任意）
- 出力: 設定ファイル作成（既存は上書き確認）
- 成功条件: 必須項目と認証情報のバリデーションが通ること

2) `fetch`
- 入力: `--channel-id`（省略時は設定ファイルの `youtube.channel_ids` を使用）
- 処理: YouTube Data API v3 から upcoming の動画ID一覧→詳細取得→ローカル保存
- 出力: 追加/更新/無変更の件数サマリ

3) `sync`
- 入力: なし（設定ファイルとローカルデータを使用）
- 処理: ローカルのライブ情報をTodoistタスクに作成/更新（idempotent）
- 出力: 作成/更新/スキップ/完了扱いの件数サマリ

4) `pull`
- 入力: `fetch` と同じ（`--channel-id`/`--dry-run` など）
- 処理: `fetch` → `sync` を順に実行
- 出力: fetch の作成/更新件数 + sync の作成/更新/クローズ/スキップ件数

5) `ls`
- 入力: `--status <upcoming|live|completed|canceled|any>`（任意）
- 出力: フィルタされたローカルのライブ一覧

6) `show`
- 入力: `--id <videoId>`
- 出力: ローカル保存済みのライブ詳細

7) `doctor`
- 入力: なし
- 出力: APIキー/トークン、ネットワーク、権限、保存先などの診断結果

---

## 設定（Config）

保存場所: `os.UserConfigDir()` を基準とした `koyo-doist/config.json`。Windows では `%AppData%/koyo-doist/config.json` を想定。`--config` 指定で上書き可。

JSONスキーマ（最小）:
```
{
	"youtube": {
		"api_key": "env:YOUTUBE_API_KEY",
		"channel_ids": ["UCxxxxxxxxxxxxxxxx"]
	},
	"todoist": {
		"token": "env:TODOIST_TOKEN",
		"project_id": "1234567890",
		"label": "YouTube",
		"priority": 3
	},
	"storage": { "dir": "./data" },
	"timezone": "Asia/Tokyo"
}
```

ルール:
- `env:VAR_NAME` 形式の場合、実体は環境変数から解決（未設定時はエラー）
- チャンネル指定はまず `channel_ids`（複数可）。将来的に `handles` 対応は拡張候補。

---

## 永続化（ファイルベース）

ルート: `storage.dir`（既定 `./data`）

構成:
- `data/index.json` … チャンネル一覧・最終取得時刻
- `data/youtube/{channelId}/index.json` … 当該チャンネルのライブID一覧と簡易メタ
- `data/youtube/{channelId}/{videoId}.json` … ライブ詳細（単一リソース1ファイル）
- `data/mapping/todoist.json` … `videoId -> taskId` のマッピング（冪等更新用）

ライブ詳細JSON（例・抜粋）:
```
{
	"videoId": "ABCDEFG1234",
	"url": "https://www.youtube.com/watch?v=ABCDEFG1234",
	"title": "配信タイトル",
	"channelId": "UCxxxxxxxxxxxxxxxx",
	"channelTitle": "チャンネル名",
	"status": "upcoming", // upcoming | live | completed | canceled | private
	"scheduledStartTime": "2025-08-10T12:00:00Z",
	"scheduledEndTime": null,
	"actualStartTime": null,
	"actualEndTime": null,
	"thumbnails": { "default": "...", "medium": "...", "high": "..." },
	"etag": "yt:etag-value",
	"fetchedAt": "2025-08-09T12:34:56Z",
	"updatedAt": "2025-08-09T12:34:56Z",
	"todoist": { "taskId": "9876543210", "lastSyncedAt": "2025-08-09T12:35:56Z" }
}
```

更新ルール:
- 主キーは `videoId`
- 差分検出は `etag` とフィールド比較（タイトル/開始時刻/ステータス等）
- 既存ファイルがあり差分があれば上書き保存、`updatedAt` 更新

---

## 外部API

### YouTube Data API v3（REST）
- ベース: `https://www.googleapis.com/youtube/v3/`
- 認証: API Key（クエリ `key`）
- 取得フロー:
	1. `GET /search?part=snippet&channelId={id}&eventType=upcoming&type=video&order=date&maxResults=50&key=...`
	2. 1の `videoId` を `,` 連結して
		 `GET /videos?part=snippet,liveStreamingDetails&id={ids}&key=...`
- 取得項目: `snippet.title`, `snippet.channelTitle`, `liveStreamingDetails.scheduledStartTime` 等
- 参考: チャンネルの基本情報更新が必要な場合 `GET /channels?part=snippet,statistics&id=...`
- レート制限/クォータ: バックオフ（指数的）と最小呼び出しで対応

注意:
- 公式APIを利用（スクレイピングは行わない）
- ETag が返る場合は保存し、将来的な条件付き取得に活用（対応可能な範囲で）

### Todoist REST API v2
- ベース: `https://api.todoist.com/rest/v2/`
- 認証: `Authorization: Bearer <token>`
- エンドポイント（利用想定）:
	- 作成: `POST /tasks`
	- 一覧取得: `GET /tasks?project_id=...`
	- 更新: `POST /tasks/{task_id}`（または `PATCH`、提供仕様に追従）
	- 完了: `POST /tasks/{task_id}/close`
- マッピング: `videoId -> taskId` をローカル `mapping/todoist.json` で保持（冪等性）

---

## 同期アルゴリズム（YouTube -> ローカル -> Todoist）

1) `fetch`
- チャンネルごとに upcoming の `videoId` を収集、詳細取得
- ローカルに `videoId.json` を作成/更新
- `index.json` を更新（最終取得時刻、件数）

2) `sync`
- 対象: ローカルで `status in {upcoming, live}` のエントリ
- 既存判定: `mapping/todoist.json` に `videoId` があれば対応 `taskId` を使用
- 未登録: `POST /tasks` で作成
	- `content`: `YouTube: {title} [yt:{videoId}]`
	- `description`: URL、チャンネル名、開始予定時刻等
	- `due`: `scheduledStartTime`（ユーザ設定の `timezone` で日時指定）
	- `project_id`, `labels`, `priority` は設定値
- 更新: タイトル/開始時刻/ステータスに変更があれば `POST/PATCH /tasks/{task_id}`
- キャンセル/非公開化: ポリシーにより
	- 既定: タスクを `close` し、説明に「キャンセル/非公開化」を追記
- 完了扱い: `status=completed` になり `actualEndTime` があれば `close`
- 同期結果を各エントリの `todoist.lastSyncedAt` に反映し、マッピングを保存

エッジケース:
- `scheduledStartTime` が未提供（あるいは変更）: due の再設定
- 重複作成防止: `[yt:{videoId}]` マーカーとマッピングで冪等
- タイムゾーン: `timezone` に従いローカル表示/タスクdue変換
- ネットワーク/レート制限: リトライ（指数バックオフ、上限回数）

---

## 実装方針（Go）

- 言語/モジュール: Go 1.22+（`go.mod`）、標準ライブラリ中心
- HTTP: `net/http`、`context`、`time`、`encoding/json`
- CLI: 標準で実装（`flag`）または最小限の外部（必要時のみ）
- 永続化: `os`, `path/filepath`, `fs`, `encoding/json`
- ロギング: `log/slog`（1.21+）または `log`
- 並列化: 取得時はワーカー（チャンネル単位）だがAPIクォータに配慮し控えめ

構成例（パッケージ）:
- `cmd/koyo-doist/main.go` … CLIエントリ
- `internal/config` … 設定読み書き・検証
- `internal/youtube` … APIクライアント・DTO・取得ロジック
- `internal/store` … ファイルI/O、スキーマ、インデックス
- `internal/todoist` … APIクライアント、同期待ち合わせ
- `internal/sync` … 差分判定・ポリシー

エラーハンドリング:
- 全コマンドで `context.Context` とタイムアウト（例: 10–30s）
- API応答はHTTPステータスとボディを併記してログ
- JSONパース失敗はファイル名・videoId 付きで報告

---

## テスト戦略

- ユニットテスト: ストア更新（新規/更新/無変更）、マッピング、タスク生成ロジック
- フィクスチャ: YouTube/Videos/Channels/Todoist の最小JSONを `testdata/` に用意
- E2E（軽量）: `--dry-run` で外部変更なしに差分を確認
- 時刻系: 固定クロック注入で安定化

---

## セキュリティ/運用

- 認証情報は環境変数参照（`env:`）、設定ファイルへ平文直書きは推奨しない
- ログにトークン/キーは出力しない（マスキング）
- Windows/他OSでのパスは `os.UserConfigDir()` / `UserCacheDir()` / `UserHomeDir()` を使用

---

## 将来拡張

- YouTubeハンドル指定サポート、複数チャンネル横断 `fetch`
- キャッシュ/条件付きGET（ETag/If-None-Match）の有効活用
- 予定開始のリマインド自動化（Todoist リマインダー設定）
- 進行中ライブのステータス更新（`live` → `completed` 検出）

---

## 成功基準（Definition of Done）

- `init`, `fetch`, `sync` が動作し、`--dry-run` で差分が確認できる
- ローカルに `videoId.json` が生成され、変更があれば上書き更新される
- Todoistにタスクが冪等に作成/更新される（重複なし）
- 基本操作は標準ライブラリで実装（外部は必要最小限）

