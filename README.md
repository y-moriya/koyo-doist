# koyo-doist

YouTube upcoming lives -> local files -> Todoist sync CLI.

## Build

- Go 1.22+ recommended.

```
go build ./...
```

## Run (help)

```
go run ./cmd/koyo-doist --help
```

## Install from GitHub

Go 1.20+ で `go install` によりGitHubから直接インストール可能です。

```
go install github.com/y-moriya/koyo-doist/cmd/koyo-doist@latest
```

インストール後、`koyo-doist` が `GOBIN`（または `GOPATH/bin`）に配置されます。

## Quick start

```
# 1) init config (channel and project)
go run ./cmd/koyo-doist init --channel-id UCxxxxxxxxxxxxxxxx --todoist-project-id 1234567890

# 2) set env secrets
# setx YOUTUBE_API_KEY <yourkey>
# setx TODOIST_TOKEN <yourtoken>

# 3) fetch
go run ./cmd/koyo-doist fetch --dry-run

# 4) sync to Todoist
go run ./cmd/koyo-doist sync --dry-run
```
