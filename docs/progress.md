## 進捗レポート（2025-08-09）

本プロジェクトは、YouTubeの指定チャンネルの今後のライブを取得し、ローカル保存・Todoist同期するGo製CLIです。現状と次の作業をまとめます。

### 目標要件トラッキング
- [x] YouTube 指定チャンネルの今後のライブ（upcoming）取得
- [x] 取得データのファイルベース保存（新規/更新）
- [x] Go標準ライブラリ中心の実装（外部依存なし）
- [x] ローカル保存データをTodoistへ同期（作成/更新/クローズ）
- [x] CLI 操作（init/fetch/sync/ls/show/doctor）
- [ ] 差分の詳細なdry-run出力（現状は件数のみ）
- [ ] ETag/条件付きGETの活用・レート制限対応の強化
- [ ] 単体テスト/フィクスチャ/E2E（dry-run）

---

## 実装状況の概要

### CLI（`cmd/koyo-doist/main.go`）
- サブコマンド:
  - `init` 設定作成（チャンネルID/プロジェクトID必須）。`--config`/`--data-dir` 指定可。
  - `fetch` YouTube upcoming 取得→ローカル保存。`--dry-run` で書き込みなし差分カウント。
  - `sync` ローカル→Todoist 同期。冪等（videoId↔taskIdマッピング）。`--dry-run` 対応。
  - `ls` ローカルのライブ一覧。`--status` フィルタ。
  - `show` 指定 `--id=<videoId>` の詳細をJSON出力。
  - `doctor` 設定と環境変数の存在チェック。

### 設定（`internal/config`）
- 既定パス: `os.UserConfigDir()/koyo-doist/config.json`（Windows例: `%AppData%/koyo-doist/config.json`）
- シークレット解決: `env:VAR` 記法で環境変数から読み込み

### モデル（`internal/model`）
- `Live` 構造体（基本メタ/時刻/ステータス/ETag/Todoist情報）。`EqualsShallow` で簡易差分判定。

### ストア（`internal/store`）
- 保存先: `data/youtube/{channelId}/{videoId}.json`
- 一覧/検索: `ListLives` と `FindByVideoID`
- マッピング: `data/mapping/todoist.json` に `videoId -> taskId`

### YouTube クライアント（`internal/youtube`）
- Data API v3 を使用（REST, `net/http`）。
- フロー: `search?eventType=upcoming` → `videos?part=snippet,liveStreamingDetails&id=...`
- 取得値を `model.Live` にマッピング（`ScheduledStart` 等はRFC3339をUTCでパース）

### Todoist クライアント（`internal/todoist`）
- REST v2 のタスク作成/更新/クローズを実装。
- `BuildTask` で `Live` から `Task` を生成（contentに `[yt:{videoId}]` マーカー含む、dueはUTC/RFC3339）。

### 同期ロジック（`internal/sync`）
- 対象: `status in {upcoming, live}` のみを作成/更新。
- `completed/canceled/private` は（taskId があれば）`close` する方針。
- 冪等性: `mapping.items[videoId] = taskId` と content のマーカーで担保。

---

## データ/設定レイアウト

- 設定: `%AppData%/koyo-doist/config.json`（Windows）
- データ: 既定 `./data`
  - `data/youtube/{channelId}/{videoId}.json`
  - `data/mapping/todoist.json`

`Live` JSON 主要フィールド:
- `videoId`, `url`, `title`, `channelId`, `channelTitle`, `status`
- `scheduledStartTime`, `scheduledEndTime`, `actualStartTime`, `actualEndTime`
- `etag`, `fetchedAt`, `updatedAt`, `todoist.taskId`, `todoist.lastSyncedAt`

---

## 実行確認（ローカル）

- ビルド: OK
- ヘルプ: OK（`go run ./cmd/koyo-doist --help`）
- doctor: 設定未作成時はエラー表示（正常）。`init` 実行後はキー/トークンの存在チェックを実施。

PowerShell 実行例（Windows）:

```powershell
# 1) 設定を作成
go run ./cmd/koyo-doist init --channel-id <YouTubeChannelID> --todoist-project-id <ProjectID>

# 2) シークレット設定（現在のセッションのみ）
$Env:YOUTUBE_API_KEY = "<your key>"
$Env:TODOIST_TOKEN  = "<your token>"

# 3) 取得（dry-runで件数のみ表示）
go run ./cmd/koyo-doist fetch --dry-run

# 4) 同期（dry-runでTodoist変更なし）
go run ./cmd/koyo-doist sync --dry-run

# 5) 保存内容の確認
go run ./cmd/koyo-doist ls
go run ./cmd/koyo-doist show --id <videoId>
```

---

## 品質ゲート（現時点）

- Build: PASS（`go build ./...`）
- Lint/Typecheck: N/A（標準ビルドでエラーなし）
- Unit tests: N/A（未実装）
- Smoke: PASS（help/doctor起動、エラー表示含め想定通り）

---

## 既知の課題/未対応

- YouTube: レート制限/クォータ対策（指数バックオフ、最小呼び出し）。ETagを保存済みだが条件付きGET未対応。
- Todoist: 更新エンドポイントはPOSTで暫定実装。仕様に合わせてPATCH等へ調整の可能性あり。
- `fetch --dry-run`: 差分の件数のみ。どの項目が変わるのか詳細表示が未対応。
- ログ出力: `--verbose` フラグは将来のslog導入のプレースホルダ。
- テスト: `store` 差分、`BuildTask`、`sync` 分岐などのユニットテスト未追加。

---

## 直近の次アクション（優先度順）

1) fetchのdry-run強化
   - 差分の詳細（title/開始時刻/status/etag）を一覧表示
   - 代表例: `+` 新規, `~` 変更（どのフィールドか明示）

2) Todoist更新方式の再確認
   - REST v2 の最新仕様に追従（PATCH可否/POSTの互換性）
   - 更新時の差分最小化（変更点のみ送信）

3) レート制限/バックオフ
   - HTTP 429/5xx で指数バックオフ（上限回数あり）
   - チャンネルごとの取得間隔調整

4) テスト整備
   - `testdata/` にYouTube/Todoist最小JSONフィクスチャ
   - `store` の新規/更新/無変更ケース
   - `sync` の created/updated/closed/skip 分岐

5) ステータス遷移の追跡
   - `live` → `completed` 検出でTodoistをclose
   - `private`/`canceled` の扱いの明確化（メモ追記など）

---

## 補足（設計メモ）

- 外部依存はなし（標準ライブラリのみ）。必要最小限でのHTTP/JSON実装。
- Windows/他OSのパスは `os.UserConfigDir()` / `./data` 既定。`--config`/`--data-dir` で上書き可能。
- 冪等性: `mapping/todoist.json` とタスクcontentの `[yt:{videoId}]` で重複作成防止。

---

このドキュメントは実装の現状を反映しており、次の開発ステップに必要なコンテキスト（設計/動作/課題/TODO）を包含しています。
