package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"

	"magpie/internal/app"
	"magpie/internal/core/acp"
	"magpie/internal/core/applog"
	"magpie/internal/core/browsersync"
	"magpie/internal/core/config"
	"magpie/internal/core/db"
	"magpie/internal/core/feed"
	"magpie/internal/core/library"
	"magpie/internal/core/mcpserver"
	"magpie/internal/core/organize"
	"magpie/internal/core/resource"
	"magpie/internal/core/scheduler"
	"magpie/internal/core/scraper"
	"magpie/internal/core/scraper/sites"
	"magpie/internal/core/task"
	"magpie/internal/model"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func init() {
	application.RegisterEvent[app.TaskItem]("task:updated")
	application.RegisterEvent[uint]("metadata:updated")
	application.RegisterEvent[string]("library:updated")
	application.RegisterEvent[acp.Event]("acp:event")
	application.RegisterEvent[applog.Entry]("log:entry")
	application.RegisterEvent[app.UpdateProgress]("update:progress")
}

func resolveDataDir() string {
	if envDir := os.Getenv("MAGPIE_DATA_DIR"); envDir != "" {
		return envDir
	}
	if runtime.GOOS == "android" {
		if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
			return filepath.Join(cfgDir, "Magpie", "data")
		}
		if home := os.Getenv("HOME"); home != "" {
			return filepath.Join(home, "Magpie", "data")
		}
		return filepath.Join(os.TempDir(), "Magpie", "data")
	}
	// Preserve dev workspace ./data if it already exists.
	if st, err := os.Stat(filepath.Join(".", "data")); err == nil && st.IsDir() {
		return filepath.Join(".", "data")
	}
	// Portable mode next to magpie.exe when portable.flag or data/ exists.
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		if _, err := os.Stat(filepath.Join(exeDir, "portable.flag")); err == nil {
			return filepath.Join(exeDir, "data")
		}
		if st, err := os.Stat(filepath.Join(exeDir, "data")); err == nil && st.IsDir() {
			return filepath.Join(exeDir, "data")
		}
	}
	// Default for MSI / Program Files installations: per-user AppData (writable & survives MSI upgrades).
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "Magpie", "data")
		}
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "Magpie", "data")
	}
	return filepath.Join(".", "data")
}

// nativeWindowTheme keeps the Windows title bar on the app's paper palette
// (frontend/src/index.css) instead of the system accent colour.
func nativeWindowTheme() *application.WindowTheme {
	return &application.WindowTheme{
		TitleBarColour:  application.NewRGBPtr(0xf5, 0xf2, 0xeb),
		TitleTextColour: application.NewRGBPtr(0x19, 0x18, 0x17),
		BorderColour:    application.NewRGBPtr(0xe2, 0xdd, 0xd0),
	}
}

func main() {
	dataDir := resolveDataDir()
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}

	_ = applog.InitFile(filepath.Join(absDataDir, "magpie.log"))
	defer applog.CloseFile()
	applog.Info("system", "Magpie 启动，数据目录: %s", absDataDir)

	cfg, cfgPath, err := config.LoadOrCreate(absDataDir)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	dbPath := filepath.Join(absDataDir, "magpie.db")
	gormDB, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer func() {
		if closeErr := db.Close(gormDB); closeErr != nil {
			log.Printf("close database error: %v", closeErr)
		}
	}()

	resStore, err := resource.NewStore(absDataDir, gormDB)
	if err != nil {
		log.Fatalf("init resource store: %v", err)
	}

	settingsSvc := app.NewSettingsService(cfg, cfgPath)
	systemSvc := app.NewSystemService(gormDB, resStore, absDataDir, dbPath)
	metadataSvc := app.NewMetadataService(gormDB, resStore)
	// Derive cropped posters for previously cached covers asynchronously on startup.
	go metadataSvc.BackfillCroppedPosters()
	actorSvc := app.NewActorService(gormDB, resStore)
	taskSvc := app.NewTaskService(gormDB)

	registry := scraper.NewRegistry(sites.All()...)
	organizer := organize.NewOrganizer(gormDB, resStore, absDataDir)
	taskMgr := task.NewManager(
		gormDB,
		registry,
		resStore,
		settingsSvc.GetConfig,
		nil,
		nil,
	)
	scanner := library.NewScanner(gormDB, taskMgr.EnqueueScrape, taskMgr.EnqueueOrganize, nil)
	taskMgr.SetScanner(scanner)
	taskMgr.SetOrganizer(organizer)

	watcher := library.NewWatcher(gormDB, scanner, 2*time.Second)

	feedPoller := feed.NewPoller(gormDB, taskMgr.EnqueueScrape)
	feedSvc := app.NewFeedService(gormDB, feedPoller, settingsSvc.GetConfig, scraper.NewTLSClient)

	sched := scheduler.New(gormDB, map[string]scheduler.ActionFunc{
		scheduler.KindFeedFetchAll: func(ctx context.Context) (string, error) {
			var feeds []model.Feed
			if err := gormDB.Where("enabled = ?", true).Find(&feeds).Error; err != nil {
				return "", err
			}
			cfg := settingsSvc.GetConfig()
			client, err := scraper.NewTLSClient(cfg.Network.ProxyURL, cfg.Network.TimeoutSeconds)
			if err != nil {
				return "", err
			}
			client = scraper.WrapWithUserAgent(client, cfg.Network.UserAgent)
			newCnt, scrapeCnt := 0, 0
			for i := range feeds {
				cookies := feed.MatchSiteCookies(feeds[i].URL, cfg.Scraping.SiteCookies, cfg.Scraping.SiteMirrors)
				if r, fErr := feedPoller.FetchFeedWithCookies(ctx, &feeds[i], client, cookies); fErr == nil && r != nil {
					newCnt += r.NewItems
					scrapeCnt += r.QueuedScrape
				}
			}
			return fmt.Sprintf("拉取 %d 个源：新增 %d，入队刮削 %d", len(feeds), newCnt, scrapeCnt), nil
		},
		scheduler.KindLibraryScanAll: func(_ context.Context) (string, error) {
			var libs []model.Library
			if err := gormDB.Find(&libs).Error; err != nil {
				return "", err
			}
			for _, l := range libs {
				_, _ = taskMgr.EnqueueScan(l.ID)
			}
			return fmt.Sprintf("已入队扫描 %d 个媒体库", len(libs)), nil
		},
		scheduler.KindCleanupResources: func(_ context.Context) (string, error) {
			r, err := resStore.CleanupUnused()
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("清理 %d 个未引用资源（释放 %.2f MB）", r.RemovedCount, float64(r.ReclaimedBytes)/(1024*1024)), nil
		},
	})
	scheduleSvc := app.NewScheduleService(gormDB, sched)

	librarySvc := app.NewLibraryService(gormDB, taskMgr, watcher, organizer)
	scrapeSvc := app.NewScrapeService(gormDB, registry, taskMgr, metadataSvc, settingsSvc.GetConfig)
	browserSyncMgr := browsersync.NewManager(absDataDir)
	defer func() {
		_ = browserSyncMgr.Cancel()
	}()
	app.SetScrapeServiceBrowserSync(scrapeSvc, browserSyncMgr)

	var emitFn func(eventName string, payload any)
	mcpSrv := mcpserver.NewServer(mcpserver.Backend{
		DB:            gormDB,
		EnqueueScrape: taskMgr.EnqueueScrape,
		EnqueueScan:   taskMgr.EnqueueScan,
		EmitEvent: func(eventName string, payload any) {
			if emitFn != nil {
				emitFn(eventName, payload)
			}
		},
	})
	acpSvc := app.NewAcpService(settingsSvc.GetConfig, mcpSrv, absDataDir)

	wailsApp := application.New(application.Options{
		Name:        "Magpie",
		Description: "Personal Media Metadata Manager",
		Services: []application.Service{
			application.NewService(systemSvc),
			application.NewService(metadataSvc),
			application.NewService(actorSvc),
			application.NewService(feedSvc),
			application.NewService(scheduleSvc),
			application.NewService(scrapeSvc),
			application.NewService(librarySvc),
			application.NewService(taskSvc),
			application.NewService(settingsSvc),
			application.NewService(acpSvc),
		},
		Assets: application.AssetOptions{
			Handler: resource.NewAssetHandler(application.AssetFileServerFS(assets), resStore),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	emitFn = func(eventName string, payload any) {
		switch eventName {
		case "task:updated":
			if t, ok := payload.(model.Task); ok {
				wailsApp.Event.Emit("task:updated", app.ToTaskItem(t))
			}
		case "metadata:updated":
			if id, ok := payload.(uint); ok {
				wailsApp.Event.Emit("metadata:updated", id)
			}
		case "library:updated":
			if label, ok := payload.(string); ok {
				wailsApp.Event.Emit("library:updated", label)
			}
		}
	}
	taskMgr.SetEmitter(emitFn)
	scanner.SetCallbacks(taskMgr.EnqueueScrape, taskMgr.EnqueueOrganize, emitFn)
	app.SetAcpServiceEmitter(acpSvc, func(ev acp.Event) {
		wailsApp.Event.Emit("acp:event", ev)
	})
	applog.SetEmitter(func(entry applog.Entry) {
		wailsApp.Event.Emit("log:entry", entry)
	})
	applog.Info("system", "已就绪：注册 %d 个刮削站点，数据库 %s", len(registry.List()), dbPath)

	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	taskMgr.Start(workerCtx)
	if err := watcher.Start(workerCtx); err != nil {
		log.Printf("start library watcher warning: %v", err)
	}
	if err := sched.Start(workerCtx); err != nil {
		log.Printf("start scheduler warning: %v", err)
	}
	defer func() {
		acpSvc.Shutdown()
		cancelWorkers()
		sched.Stop()
		watcher.Stop()
		taskMgr.Wait()
	}()

	mainWindow := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Magpie",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 640,
		URL:       "/",
		Windows: application.WindowsWindow{
			Theme: application.Light,
			CustomTheme: application.ThemeSettings{
				LightModeActive:   nativeWindowTheme(),
				LightModeInactive: nativeWindowTheme(),
			},
		},
	})

	app.SetLibraryDirectoryPicker(librarySvc, func() (string, error) {
		return wailsApp.Dialog.OpenFile().
			AttachToWindow(mainWindow).
			CanChooseDirectories(true).
			CanChooseFiles(false).
			SetTitle("选择媒体库目录").
			PromptForSingleSelection()
	})
	app.SetLibraryConfigGetter(librarySvc, settingsSvc.GetConfig)
	app.SetLibraryPlayerPicker(librarySvc, func() (string, error) {
		return wailsApp.Dialog.OpenFile().
			AttachToWindow(mainWindow).
			CanChooseDirectories(false).
			CanChooseFiles(true).
			SetTitle("选择外部播放器").
			AddFilter("可执行程序 (*.exe)", "*.exe").
			PromptForSingleSelection()
	})

	app.SetMetadataTransferDialogs(metadataSvc,
		func() (string, error) {
			dlg := wailsApp.Dialog.SaveFile()
			dlg.SetOptions(&application.SaveFileDialogOptions{
				Title:                "导出片库元数据",
				Filename:             "magpie-metadata-" + time.Now().Format("20060102-150405") + ".json",
				CanCreateDirectories: true,
				Filters: []application.FileFilter{
					{DisplayName: "Magpie 元数据 (*.json)", Pattern: "*.json"},
				},
			})
			return dlg.AttachToWindow(mainWindow).PromptForSingleSelection()
		},
		func() (string, error) {
			return wailsApp.Dialog.OpenFile().
				AttachToWindow(mainWindow).
				CanChooseDirectories(false).
				CanChooseFiles(true).
				SetTitle("导入片库元数据").
				AddFilter("Magpie 元数据 (*.json)", "*.json").
				PromptForSingleSelection()
		},
	)

	var isQuitting atomic.Bool

	app.SetSystemServiceHooks(
		systemSvc,
		settingsSvc.GetConfig,
		func(p app.UpdateProgress) {
			wailsApp.Event.Emit("update:progress", p)
		},
		func() {
			isQuitting.Store(true)
			wailsApp.Quit()
		},
	)

	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !isQuitting.Load() && settingsSvc.GetConfig().App.CloseToTray {
			mainWindow.Hide()
			e.Cancel()
		}
	})

	if runtime.GOOS != "android" && runtime.GOOS != "ios" {
		systemTray := wailsApp.SystemTray.New()
		systemTray.SetTooltip("Magpie")
		if runtime.GOOS == "darwin" {
			systemTray.SetTemplateIcon(icons.SystrayMacTemplate)
		} else {
			systemTray.SetIcon(appIcon)
			systemTray.SetDarkModeIcon(appIcon)
		}

		showMainWindow := func() {
			mainWindow.Show()
			mainWindow.Focus()
		}

		trayMenu := wailsApp.NewMenu()
		trayMenu.Add("显示主窗口").OnClick(func(_ *application.Context) {
			showMainWindow()
		})
		trayMenu.AddSeparator()
		trayMenu.Add("退出 Magpie").OnClick(func(_ *application.Context) {
			isQuitting.Store(true)
			wailsApp.Quit()
		})
		systemTray.SetMenu(trayMenu)
		systemTray.OnClick(showMainWindow)
	}

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}
