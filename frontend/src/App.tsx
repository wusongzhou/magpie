import { useEffect, useState } from "react";
import { HashRouter, Navigate, Route, Routes } from "react-router-dom";
import { MotionConfig } from "motion/react";
import { Toaster } from "sonner";
import { SystemService, type AppInfo } from "../bindings/magpie/internal/app";
import AppLayout from "./components/AppLayout";
import LibraryPage from "./pages/LibraryPage";
import DetailPage from "./pages/DetailPage";
import ActorsPage from "./pages/ActorsPage";
import MediaLibrariesPage from "./pages/MediaLibrariesPage";
import FeedsPage from "./pages/FeedsPage";
import TasksPage from "./pages/TasksPage";
import AssistantPage from "./pages/AssistantPage";
import LogsPage from "./pages/LogsPage";
import SettingsPage from "./pages/SettingsPage";

export default function App() {
  const [appInfo, setAppInfo] = useState<AppInfo | null>(null);

  useEffect(() => {
    void (async () => {
      try {
        const info = await SystemService.GetAppInfo();
        setAppInfo(info);
      } catch (err) {
        console.error("Failed to initialize app info:", err);
      }
    })();
  }, []);

  useEffect(() => {
    const onContextMenu = (e: MouseEvent) => {
      const target = e.target as HTMLElement | null;
      if (target?.closest('input, textarea, [contenteditable="true"]')) return;
      const sel = window.getSelection()?.toString().trim();
      if (sel) return;
      e.preventDefault();
    };
    document.addEventListener("contextmenu", onContextMenu);
    return () => document.removeEventListener("contextmenu", onContextMenu);
  }, []);

  return (
    <MotionConfig reducedMotion="user">
      <HashRouter>
        <Toaster
          position="top-right"
          theme="light"
          offset={{ top: 64 }}
          mobileOffset={{ top: 64, bottom: 72 }}
          toastOptions={{
            className: "!rounded-lg !border-border !bg-card !text-foreground",
          }}
        />
        <AppLayout>
          <Routes>
            <Route path="/" element={<LibraryPage />} />
            <Route path="/metadata/:id" element={<DetailPage />} />
            <Route path="/actors" element={<ActorsPage />} />
            <Route path="/actors/:id" element={<ActorsPage />} />
            <Route path="/libraries" element={<MediaLibrariesPage />} />
            <Route path="/feeds" element={<FeedsPage />} />
            <Route path="/tasks" element={<TasksPage />} />
            <Route path="/assistant" element={<AssistantPage />} />
            <Route path="/logs" element={<LogsPage />} />
            <Route path="/settings" element={<SettingsPage appInfo={appInfo} />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </AppLayout>
      </HashRouter>
    </MotionConfig>
  );
}
