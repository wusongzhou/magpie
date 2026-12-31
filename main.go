package main

import (
	"context"
	"embed"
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
	"magpie/internal/core/config"
	"magpie/internal/core/db"
	"magpie/internal/core/library"
	"magpie/internal/core/organize"
	"magpie/internal/core/resource"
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
}

func resolveDataDir() string {
	if envDir := os.Getenv("MAGPIE_DATA_DIR"); envDir != "" {
		return envDir
	}
	return filepath.Join(".", "data")
}

func main() {
	dataDir := resolveDataDir()
	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		log.Fatalf("resolve data dir: %v", err)
	}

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
	systemSvc := app.NewSystemService(gormDB, absDataDir, dbPath)
	metadataSvc := app.NewMetadataService(gormDB, resStore)
	taskSvc := app.NewTaskService(gormDB)

	registry := scraper.NewRegistry(sites.All()...)
	organizer := organize.NewOrganizer(gormDB, resStore, absDataDir)
	taskMgr := task.NewManager(
		gormDB,
		registry,
		resStore,
		settingsSvc.GetConfig,
		scraper.NewTLSClient,
		nil,
	)
	scanner := library.NewScanner(gormDB, taskMgr.EnqueueScrape, taskMgr.EnqueueOrganize, nil)
	taskMgr.SetScanner(scanner)
	taskMgr.SetOrganizer(organizer)

	watcher := library.NewWatcher(gormDB, scanner, 2*time.Second)

	librarySvc := app.NewLibraryService(gormDB, taskMgr, watcher, organizer)
	scrapeSvc := app.NewScrapeService(gormDB, registry, taskMgr, metadataSvc, settingsSvc.GetConfig)

	wailsApp := application.New(application.Options{
		Name:        "Magpie",
		Description: "Personal Media Metadata Manager",
		Services: []application.Service{
			application.NewService(systemSvc),
			application.NewService(metadataSvc),
			application.NewService(scrapeSvc),
			application.NewService(librarySvc),
			application.NewService(taskSvc),
			application.NewService(settingsSvc),
		},
		Assets: application.AssetOptions{
			Handler: resource.NewAssetHandler(application.AssetFileServerFS(assets), resStore),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	emitFn := func(eventName string, payload any) {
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

	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	taskMgr.Start(workerCtx)
	if err := watcher.Start(workerCtx); err != nil {
		log.Printf("start library watcher warning: %v", err)
	}
	defer func() {
		cancelWorkers()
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
	})

	var isQuitting atomic.Bool

	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !isQuitting.Load() && settingsSvc.GetConfig().App.CloseToTray {
			mainWindow.Hide()
			e.Cancel()
		}
	})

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

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}
