# Magpie

基于 **Go + Wails v3 + GORM (纯 Go SQLite) + React + TypeScript + Ant Design** 的私人影片元数据管理桌面应用。

## 核心特性

- **元数据与本地视频解耦**：以番号（大小写不敏感）为主键管理影片档案，无本地文件也可提前录入与刮削；后续下载视频落盘后自动按番号关联。
- **多源刮削与字段级择优**：内置 `JavDB` / `JavBus` 爬虫（纯 Go `tls-client` 浏览器指纹模拟 + 代理支持），支持全局站点顺序、单字段优先级、字段锁定（手动编辑自动上锁）、多源对比与离线重新聚合。
- **媒体库监控与整理落盘**：支持目录扫描与 `fsnotify` 实时防抖监控、文件名相位与外挂字幕识别、手动指认番号、路径模板整理（`move` / `copy` / `hardlink` / `symlink` / `strm`）、Emby / Jellyfin 兼容 NFO 输出以及纯 Go 封面角标水印（不修改缓存原图）。
- **原生桌面体验**：零 CGO 单文件 Windows 分发、原生系统托盘（关闭最小化到托盘）以及暖纸张编辑风 UI（支持浅色 / 深色切换）。

## 开发与构建

前置环境：Go 1.27+、Bun 1.4+、[Wails v3 CLI](https://v3.wails.io/)（`v3.2.0`）。

```bash
# 安装 Wails v3 CLI
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0

# 开发模式（热重载）
wails3 dev

# 运行全部 Go 离线单元测试（零 CGO）
CGO_ENABLED=0 go test -v ./...

# 构建生产版
wails3 build
```
