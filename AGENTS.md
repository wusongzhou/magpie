# AGENTS.md — Magpie

Guidance for AI coding agents (Codex, CodeBuddy, Gemini CLI, Antigravity, etc.) working in this repository.

## 1. Project Overview

**Magpie** is a Windows-first personal video metadata manager desktop application inspired by `sqzw-x/amane`, built with a pure-Go backend and an editorial-minimalist React frontend.

- **Backend**: Go 1.27+ · Wails v3 (`v3.2.0`) · GORM · pure-Go `github.com/glebarez/sqlite` (**strictly `CGO_ENABLED=0`**, zero CGO)
- **Frontend**: React 18 · TypeScript · Vite 8 · Tailwind CSS v4 · shadcn/ui (Radix UI + Lucide + Sonner) · **Bun** package manager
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
    schedule_service.go              # Cron jobs
    scrape_service.go                # ScrapeNumber (with optional metadataId), Reaggregate, TestSite / TestSites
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
    scraper/                         # TLS-impersonating HTTP client (doRequest), Registry, ProbeableSite, 26 built-in sites under sites/
    task/                            # Persistent SQLite worker queue (4-way bounded parallel site scraping)
frontend/
  bindings/                          # Auto-generated by `wails3 generate bindings` — NEVER hand-edit
  src/
    components/
      AppLayout.tsx                  # Top nav: 片库 / 演员 / 媒体库 / 订阅 / 任务 / 助理 / 日志 / 设置
      settings/                      # Modular settings sections (ConnectivitySection, AcpSection)
      ui/                            # shadcn/ui primitives
    hooks/useDebouncedValue.ts
    lib/constants.ts
    pages/                           # LibraryPage, DetailPage, ActorsPage, MediaLibrariesPage, FeedsPage, TasksPage, AssistantPage, LogsPage, SettingsPage
build/windows/
  icon.ico, info.json, wails.exe.manifest
  wix/magpie.wxs                     # WiX v5 MSI installer definition (fixed UpgradeCode + MajorUpgrade)
.github/workflows/release.yml        # Tag-only (`v*`) Windows release workflow (MSI + ZIP + SHA256SUMS)
```

---

## 4. Build, Test & Run Commands (Windows PowerShell 5.1)

Note: On Windows PowerShell 5.1, do **not** use `&&` or `||`; use `;` and check `$LASTEXITCODE`.

### Regenerate Wails TypeScript Bindings (must produce 0 warnings)
```powershell
wails3 generate bindings -clean=true -ts -i
```

### Build Frontend
```powershell
Push-Location frontend; bun run build; Pop-Location
```

### Run All Go Unit Tests (Zero CGO, Offline Only)
```powershell
$env:CGO_ENABLED="0"; go test -count=1 ./...
```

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
   - Use package-level helpers in `internal/app` instead (see `SetLibraryDirectoryPicker`, `SetScrapeServiceHTTPFactory`, `SetAcpServiceEmitter`).
4. **Multi-Entry per Number (Same-Number Collisions)**:
   - `metadata.number` is intentionally **non-unique** (`idx_metadata_number_lookup`) to support studio collisions and censored/uncensored variants sharing a number.
   - Always pass `metadataId` in `ScrapeRequest` when re-scraping an existing entry.
   - Never blindly auto-link a local file when multiple `Metadata` entries match its number — rely on `pickUniqueMetadataForFile` (studio in path / mosaic vs `contentType`) and leave ambiguous files unlinked for manual selection via `BindMediaFileToMetadata`.
5. **Adding or Modifying Scraping Sites**:
   - Implement `scraper.Site` in `internal/core/scraper/sites/`, optionally implement `scraper.ProbeableSite` if connectivity testing requires a custom probe path/headers/token check, and register in `sites/all.go` and `config.DefaultContentRoutes()`.
   - Every site **must** have offline HTML/JSON fixture unit tests using a mock `scraper.HTTPClient`. **Never make live network requests inside `go test`.**
6. **MSI & Data Directory Safety**:
   - MSI installs into read-only `C:\Program Files\Magpie\`. `resolveDataDir()` in `main.go` routes MSI installs to `%LOCALAPPDATA%\Magpie\data` (writable and preserved across upgrades), while keeping `./data` in dev workspaces and `<exeDir>/data` when `portable.flag` is present.
   - **Never change** `UpgradeCode="7A9B4C2D-8E1F-4B5A-9C3D-6E2F1A8B7C4E"` in `build/windows/wix/magpie.wxs`; changing it breaks in-place MSI upgrades.
7. **Git & Release Discipline**:
   - Do **not** add branch-push CI workflows (`push: branches: [main]`). GitHub Actions should only run on `v*` tags (`.github/workflows/release.yml`).
   - Do **not** automatically create or push Git tags when pushing `main` unless explicitly requested by the user.
   - Keep `bin/`, `data/`, `frontend/dist/`, and temporary `.syso` files untracked.
