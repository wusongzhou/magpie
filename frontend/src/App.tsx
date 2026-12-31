import { useCallback, useEffect, useState } from "react";
import { HashRouter, Navigate, Route, Routes } from "react-router-dom";
import { App as AntdApp, ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";
import { SettingsService, SystemService, type AppInfo } from "../bindings/magpie/internal/app";
import type { Config } from "../bindings/magpie/internal/core/config";
import { buildAnthropicTheme } from "./theme/anthropic";
import AppLayout from "./components/AppLayout";
import LibraryPage from "./pages/LibraryPage";
import DetailPage from "./pages/DetailPage";
import MediaLibrariesPage from "./pages/MediaLibrariesPage";
import TasksPage from "./pages/TasksPage";
import SettingsPage from "./pages/SettingsPage";

export default function App() {
  const [darkMode, setDarkMode] = useState(false);
  const [appInfo, setAppInfo] = useState<AppInfo | null>(null);
  const [config, setConfig] = useState<Config | null>(null);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", darkMode ? "dark" : "light");
  }, [darkMode]);

  useEffect(() => {
    void (async () => {
      try {
        const [info, cfg] = await Promise.all([
          SystemService.GetAppInfo(),
          SettingsService.GetConfig(),
        ]);
        setAppInfo(info);
        setConfig(cfg);
        setDarkMode(cfg.app.theme === "dark");
      } catch (err) {
        console.error("Failed to initialize app state:", err);
      }
    })();
  }, []);

  const handleToggleDarkMode = useCallback(
    async (nextDark: boolean) => {
      setDarkMode(nextDark);
      if (!config) return;
      const nextCfg: Config = {
        ...config,
        app: {
          ...config.app,
          theme: nextDark ? "dark" : "light",
        },
      };
      try {
        const saved = await SettingsService.UpdateConfig(nextCfg);
        setConfig(saved);
      } catch (err) {
        console.error("Failed to persist theme setting:", err);
      }
    },
    [config],
  );

  const handleConfigUpdated = useCallback((nextCfg: Config) => {
    setConfig(nextCfg);
    if (nextCfg.app.theme === "dark") {
      setDarkMode(true);
    } else if (nextCfg.app.theme === "light") {
      setDarkMode(false);
    }
  }, []);

  return (
    <ConfigProvider locale={zhCN} theme={buildAnthropicTheme(darkMode)}>
      <AntdApp>
        <HashRouter>
          <AppLayout
            darkMode={darkMode}
            onToggleDarkMode={handleToggleDarkMode}
            appInfo={appInfo}
          >
            <Routes>
              <Route path="/" element={<LibraryPage />} />
              <Route path="/metadata/:id" element={<DetailPage />} />
              <Route path="/libraries" element={<MediaLibrariesPage />} />
              <Route path="/tasks" element={<TasksPage />} />
              <Route
                path="/settings"
                element={
                  <SettingsPage
                    appInfo={appInfo}
                    onConfigUpdated={handleConfigUpdated}
                  />
                }
              />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </AppLayout>
        </HashRouter>
      </AntdApp>
    </ConfigProvider>
  );
}
