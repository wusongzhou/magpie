# AGENTS.md — Magpie

Guidance for AI coding agents (Codex, CodeBuddy, Gemini CLI, Antigravity, etc.) working in this repository.

## 1. Project Overview

**Magpie** is a Windows-first personal video metadata manager desktop application inspired by `sqzw-x/amane`, built with a pure-Go backend and an editorial-minimalist React frontend.

- **Backend**: Go 1.27+ · Wails v3 (`v3.2.0`) · GORM · pure-Go `github.com/glebarez/sqlite` (**strictly `CGO_ENABLED=0`**, zero CGO)
- **Frontend**: React 18 · TypeScript · Vite 8 · Tailwind CSS v4 · shadcn/ui (Radix UI + Lucide + Sonner) · **Motion** (`motion/react`) · **Prettier** · **Bun** package manager
- **AI Integration**: **No** embedded heavy LLM runtime or plugin marketplace. AI assistant capabilities are delivered via **ACP (Agent Client Protocol)** (`internal/core/acp`) driving external local CLI agents (**CodeBuddy**, **Codex**, **Gemini CLI**, or custom) paired with Magpie's built-in loopback **MCP Server** (`internal/core/mcpserver`).
- **Distribution**: GitHub Releases triggered **only** by `v*` tags (`.github/workflows/release.yml`), producing a WiX v5 Windows `.msi` installer (supports in-place upgrades without uninstalling old versions), a portable `.zip`, and `SHA256SUMS.txt`.

---

## 2. Design & Product Principles

Follow these non-negotiable UI/UX rules for all frontend work:

- **Visual Language**: Anthropic-inspired **Editorial Minimalism + Warm Modernism + Swiss Graphic Design**:
  - **Tokens**: Canvas `#FAF9F5`, Ink `#141413`, Surface `#F0EEE6`, Muted `#6B6965`, Border `#DEDCD4`, Accent `#C96442`.
  - **Layout & Typography**: Max width `1280px`, horizontal padding `48–80px`, section vertical padding `96–144px` (`py-16 lg:py-24`), grid gap `24–32px`, card radius `0–8px`, `1px` hairline dividers, body line-height `1.6–1.8`, heading tracking `-0.03em`.
  - Serif display headings (`font-serif`), monospace for numbers, paths, latencies, and logs (`font-mono`).
- **Light Paper Only**: **Do NOT add dark mode or a theme toggle.**
- **Zero Bloat**: Avoid redundant SaaS explanatory subtitles under section headings, nested card-in-card boxes ("carditis"), and decorative KPI metric cards. Prefer 12-column Swiss hairline grids and quiet typography.
- **Navigation Hierarchy**: Top bar keeps **4 core primary views** on the left (`片库 / 演员 / 媒体库 / 订阅`) and a quiet utility cluster on the right (`助理` pill, `任务` icon with live count badge, `设置` icon). Low-frequency diagnostics (`运行日志`) live under Settings (`偏好设置 | 运行日志`) and TasksPage, not the main nav bar.
- **Restrained Editorial Motion**: Use `motion/react` with `<MotionConfig reducedMotion="user">` and shared presets in `frontend/src/lib/motion.ts` (`EDITORIAL_EASE`, `PAGE_TRANSITION`, `PILL_SPRING`, `SUBTLE_FADE`). Avoid bouncy springs; animate `transform`/`opacity` only.
- **Consistent Loading States**: Use `TableSkeleton`, `GallerySkeleton`, and `PageLoading` from `frontend/src/components/ui/loading.tsx` across all table/gallery/detail pages.
- **Keep Shared Frontend Constants Centralized**: Use `frontend/src/lib/constants.ts` (`CONTENT_TYPES`, `toStringRecord`, `toStringArrayRecord`) and `frontend/src/hooks/useDebouncedValue.ts` rather than duplicating type maps or debounce logic across pages.

---

## 3. Repository Map

```text
main.go                              # Wails v3 app entry, 10 Services, 5 events, SystemTray, MSI-safe resolveDataDir()
internal/
  model/                             # GORM models: Metadata, MediaFile, Library, Resource, Task, Actor, ActorAlias, UserTag, Feed, Schedule
  app/                               # Wails-bound Services (10 services) + services_test.go
    acp_service.go                   # ACP presets (CodeBuddy / Codex / Gemini / Custom) & session lifecycle
    actor_service.go                 # Actor CRUD, alias management, actor merge
    feed_service.go                  # RSS feed management & manual fetch
    library_service.go               # Media libraries, scan, bind (by number or metadataId), organize
    metadata_service.go              # Metadata CRUD, CreateVariant, ListByNumber, manual field locks, favorites/tags
    metadata_transfer.go             # Atomic JSON export & collision-safe transactional import (SetMetadataTransferDialogs)
    schedule_service.go              # Cron jobs
    scrape_service.go                # ScrapeNumber (with optional metadataId), Reaggregate, TestSite / TestSites (shared TLS client)
    settings_service.go              # TOML config load/save
    system_service.go                # AppInfo (build-time AppVersion), DashboardStats, Cleanup, TestMediaServer, ListLogs/ClearLogs
    task_service.go                  # Persistent task list & clear
  core/
    acp/                             # Pure-Go ACP stdio JSON-RPC 2.0 client (HideWindow on Windows)
    actor/                           # Actor auto-sync from metadata names
    aggregate/                       # Multi-source field priority aggregation & LockedFields protection
    applog/                          # Thread-safe ring-buffer logger + data/magpie.log + live `log:entry` events
    config/                          # data/config.toml (App, Network, Scraping + ContentRoutes + SiteTokens, Watermark, MediaServer, ACP)
    db/                              # glebarez/sqlite WAL + busy_timeout + SetMaxOpenConns(1) + AutoMigrate
    feed/                            # RSS/Atom poller (gofeed) with dedup & auto-scrape
    library/                         # Recursive scanner, collision disambiguation (pickUniqueMetadataForFile), fsnotify watcher
    mcpserver/                       # Loopback-only MCP JSON-RPC 2.0 HTTP server (random port + Bearer token)
    mediaserver/                     # Emby / Jellyfin client
    organize/                        # Path templates, Kodi/Emby/Jellyfin NFO, pure-Go cover watermark, move/copy/hardlink/symlink/strm
    parsing/                         # Number extraction, FoldNumber, NumberVariants, GuessContentType (7 types), file flags
    resource/                        # Local `/resources/` asset handler (path-traversal guarded) + SHA256 dedup downloader
    scheduler/                       # robfig/cron v3 scheduler
    scraper/                         # TLS HTTP client (doRequest), HostLimiter+429 retry, ClientPool, SiteBreaker, Registry, ProbeableSite, 26 sites
    task/                            # Persistent SQLite queue: wave-based 4-way parallel scraping + short-circuit, per-site timeout, in-flight dedup, parallel extrafanart downloads
frontend/
  .prettierrc, .prettierignore       # Frontend Prettier rules (ignores bindings/ & dist/)
  bindings/                          # Auto-generated by `wails3 generate bindings` — NEVER hand-edit
  src/
    components/
      AppLayout.tsx                  # 4 primary nav (片库/演员/媒体库/订阅) + right utility bar (助理/任务/设置)
      settings/                      # Modular settings sections (ConnectivitySection, AcpSection)
      ui/                            # shadcn/ui primitives + loading.tsx (TableSkeleton, GallerySkeleton, PageLoading)
    hooks/useDebouncedValue.ts
    lib/constants.ts, motion.ts      # Shared content-type maps, Wails map cleaners, editorial motion presets
    pages/                           # LibraryPage (with ⋯ import/export menu), DetailPage, ActorsPage, MediaLibrariesPage, FeedsPage, TasksPage, AssistantPage, LogsPage, SettingsPage
build/windows/
  icon.ico, info.json, wails.exe.manifest
  wix/magpie.wxs                     # WiX v5 MSI installer definition (fixed UpgradeCode + MajorUpgrade)
.editorconfig, .gitattributes        # UTF-8 + LF line endings across Go & Frontend
.github/workflows/release.yml        # Tag-only (`v*`) Windows release workflow (MSI + ZIP + SHA256SUMS)
```

---

## 4. Build, Test & Run Commands (Windows PowerShell 5.1)

Note: On Windows PowerShell 5.1, do **not** use `&&` or `||`; use `;` and check `$LASTEXITCODE`.

### Regenerate Wails TypeScript Bindings (must produce 0 warnings)
```powershell
wails3 generate bindings -clean=true -ts -i
```

### Format Code (Go + Frontend)
```powershell
gofmt -w .
Push-Location frontend; bun run format; Pop-Location
```

### Build Frontend
```powershell
Push-Location frontend; bun run build; Pop-Location
```

### Run All Go Unit Tests (Zero CGO, Offline Only)
```powershell
$env:CGO_ENABLED="0"; go test -count=1 ./...
```

### Run & Restart Development Server
```powershell
# 1. Stop stale magpie.exe (avoids file-lock on rebuild) and free Vite port 9245 if orphaned
Stop-Process -Name magpie -Force -ErrorAction SilentlyContinue
Get-NetTCPConnection -LocalPort 9245 -State Listen -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.OwningProcess -Force -ErrorAction SilentlyContinue }

# 2. Ensure Go / Bun / Node binaries are on PATH in non-login PowerShell sessions
$env:PATH = "$env:USERPROFILE\go\bin;$env:USERPROFILE\.bun\bin;$env:LOCALAPPDATA\nodejs;$env:PATH"

# 3. Inherit Windows system proxy (e.g. 127.0.0.1:7897) so go mod tidy / bun install don't time out
if (-not $env:HTTPS_PROXY) {
  $ie = Get-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' -ErrorAction SilentlyContinue
  if ($ie.ProxyEnable -eq 1 -and $ie.ProxyServer) {
    $env:HTTP_PROXY = "http://$($ie.ProxyServer)"
    $env:HTTPS_PROXY = "http://$($ie.ProxyServer)"
  }
}

# 4. Launch Wails v3 dev mode (zero CGO; run as a background daemon in agent tools)
$env:CGO_ENABLED = "0"
wails3 dev -config ./build/config.yml -port 9245
```
**注意事项与排查**：
- **修改后必须重启开发服务**：完成 Go 或前端代码修改并通过校验后，若当前已有开发服务在运行，先停止旧的 `magpie` 进程 / 取消旧的 `wails3 dev` 任务，再按上述完整命令重新启动，确保桌面窗口加载最新代码。
- **跨会话/新环境常见启动失败原因**：
  1. `wails3` / `bun` 不在 `PATH`（必须显式前置 `%USERPROFILE%\go\bin` 和 `%USERPROFILE%\.bun\bin`）。
  2. `go mod tidy` / `bun install` 未继承 Windows 系统代理导致超时（需自动读取并设置 `HTTP_PROXY` / `HTTPS_PROXY`）。
  3. 旧 `magpie.exe` 未退出导致覆盖编译失败，或旧 `vite`/`bun` 进程占用了 `9245` 端口。
  4. 终端日志里出现的 `"uname": executable file not found` / `"tail": executable file not found` 是 Wails Taskfile 在 Windows 下的无害提示，不影响启动；看到 `Connected to frontend dev server!` 与 `[WebView2] Environment created successfully` 即表示启动成功。

### Build Production Windows Executable
```powershell
Stop-Process -Name magpie -Force -ErrorAction SilentlyContinue
$env:CGO_ENABLED="0"
wails3 generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/wails.exe.manifest -info build/windows/info.json -out wails_windows_amd64.syso
go build -tags production -trimpath -ldflags="-w -s -H windowsgui -X magpie/internal/app.AppVersion=v0.1.0" -o bin/magpie.exe .
Remove-Item -Force -ErrorAction SilentlyContinue wails_windows_amd64.syso
```

### Launch Production Binary on Windows
Because `-H windowsgui` detaches from console, launch with `-Wait` when running as a background daemon:
```powershell
Start-Process -FilePath ".\bin\magpie.exe" -Wait
```

---

## 5. Critical Engineering Invariants & Pitfalls

1. **Strictly Zero CGO**:
   - Always use `github.com/glebarez/sqlite` (never `gorm.io/driver/sqlite`).
   - All dependencies must compile and pass tests under `CGO_ENABLED=0` on Windows.
2. **GORM `serializer:json` Gotcha**:
   - Never call `tx.Model(&m).Update("actors", slice)` on a `gorm:"serializer:json"` column — it bypasses the JSON serializer and corrupts the column.
   - Always mutate the struct field and call `tx.Select("actors").Save(&m)`.
3. **Wails v3 Binding Generator Gotcha**:
   - Never export a method on a Wails Service struct that takes a `func(...)` parameter (causes binding generator warnings/errors).
   - Use package-level helpers in `internal/app` instead (see `SetLibraryDirectoryPicker`, `SetMetadataTransferDialogs`, `SetScrapeServiceHTTPFactory`, `SetAcpServiceEmitter`).
4. **WebView2 Console Window Pitfall**:
   - **Never** pass `--enable-logging` in `application.WindowsOptions.AdditionalBrowserArgs` in `main.go` — on Windows, Chromium/Edge WebView2 calls `AllocConsole()` and spawns an unwanted visible console window titled `msedgewebview2.exe`.
5. **Multi-Entry per Number (Same-Number Collisions)**:
   - `metadata.number` is intentionally **non-unique** (`idx_metadata_number_lookup`) to support studio collisions and censored/uncensored variants sharing a number.
   - Always pass `metadataId` in `ScrapeRequest` when re-scraping an existing entry.
   - Never blindly auto-link a local file when multiple `Metadata` entries match its number — rely on `pickUniqueMetadataForFile` (studio in path / mosaic vs `contentType`) and leave ambiguous files unlinked for manual selection via `BindMediaFileToMetadata`.
   - In JSON import (`metadata_transfer.go`), only fall back to `number + contentType` matching when at least one side has an empty `Studio`; distinct non-empty studios must be imported as separate variants. Filter machine-local `derived://` URLs on export/import.
6. **Adding or Modifying Scraping Sites**:
   - Implement `scraper.Site` in `internal/core/scraper/sites/`, optionally implement `scraper.ProbeableSite` if connectivity testing requires a custom probe path/headers/token check, and register in `sites/all.go` and `config.DefaultContentRoutes()`.
   - Every site **must** have offline HTML/JSON fixture unit tests using a mock `scraper.HTTPClient`. **Never make live network requests inside `go test`.**
7. **MSI & Data Directory Safety**:
   - MSI installs into read-only `C:\Program Files\Magpie\`. `resolveDataDir()` in `main.go` routes MSI installs to `%LOCALAPPDATA%\Magpie\data` (writable and preserved across upgrades), while keeping `./data` in dev workspaces and `<exeDir>/data` when `portable.flag` is present.
   - **Never change** `UpgradeCode="7A9B4C2D-8E1F-4B5A-9C3D-6E2F1A8B7C4E"` in `build/windows/wix/magpie.wxs`; changing it breaks in-place MSI upgrades.
8. **Git & Release Discipline**:
   - Do **not** add branch-push CI workflows (`push: branches: [main]`). GitHub Actions should only run on `v*` tags (`.github/workflows/release.yml`).
   - Do **not** automatically create or push Git tags when pushing `main` unless explicitly requested by the user.
   - Keep `bin/`, `data/`, `frontend/dist/`, and temporary `.syso` files untracked.
