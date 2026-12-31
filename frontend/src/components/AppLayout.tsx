import { useEffect, useState, type ReactNode } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { Activity, Settings, Sparkles } from "lucide-react";
import { motion } from "motion/react";
import { Events } from "@wailsio/runtime";
import { TaskUpdated } from "../../bindings/events";
import { TaskService } from "../../bindings/magpie/internal/app";
import { PAGE_TRANSITION, PILL_SPRING } from "../lib/motion";
import { cn } from "../lib/utils";

interface AppLayoutProps {
  children: ReactNode;
}

const primaryNav = [
  { key: "/", label: "片库" },
  { key: "/actors", label: "演员" },
  { key: "/libraries", label: "媒体库" },
  { key: "/feeds", label: "订阅" },
];

export default function AppLayout({ children }: AppLayoutProps) {
  const location = useLocation();
  const navigate = useNavigate();
  const [activeTasks, setActiveTasks] = useState(0);

  useEffect(() => {
    const refreshActive = async () => {
      try {
        const list = await TaskService.List(50);
        const count = (list ?? []).filter(
          (t) => t.status === "running" || t.status === "pending",
        ).length;
        setActiveTasks(count);
      } catch {
        // ignore
      }
    };
    void refreshActive();
    const off = Events.On(TaskUpdated, () => {
      void refreshActive();
    });
    return () => {
      off();
    };
  }, []);

  const path = location.pathname;
  const isPrimaryActive = (key: string) =>
    key === "/" ? path === "/" || path.startsWith("/metadata/") : path === key;
  const isAssistant = path === "/assistant";
  const isTasks = path === "/tasks";
  const isSettingsOrLogs = path === "/settings" || path === "/logs";

  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col">
      <header className="sticky top-0 z-40 h-16 border-b border-border bg-surface/92 backdrop-blur-md">
        <div className="mx-auto flex h-full max-w-[1280px] items-center justify-between px-12 lg:px-20">
          {/* Left: Brand + 4 Core Primary Views */}
          <div className="flex items-center gap-10">
            <button
              type="button"
              onClick={() => navigate("/")}
              className="flex items-center gap-2.5 cursor-pointer select-none"
            >
              <img
                src="/magpie-icon.png"
                alt="Magpie"
                className="h-6 w-6 rounded-md border border-border-strong object-cover"
              />
              <span className="font-serif text-[20px] font-medium tracking-tight text-foreground">
                Magpie
              </span>
            </button>

            <nav className="flex items-center gap-7 h-16">
              {primaryNav.map((item) => {
                const active = isPrimaryActive(item.key);
                return (
                  <button
                    key={item.key}
                    type="button"
                    onClick={() => navigate(item.key)}
                    className={cn(
                      "relative flex h-full items-center text-[14px] transition-colors cursor-pointer",
                      active
                        ? "font-medium text-primary"
                        : "text-muted-foreground hover:text-primary",
                    )}
                  >
                    {item.label}
                    {active && (
                      <motion.span
                        layoutId="nav-underline"
                        transition={PILL_SPRING}
                        className="absolute bottom-[-1px] left-0 right-0 h-[2px] bg-secondary"
                      />
                    )}
                  </button>
                );
              })}
            </nav>
          </div>

          {/* Right: Quiet Utility Area (Assistant, Tasks, Settings) */}
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => navigate("/assistant")}
              className={cn(
                "inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors cursor-pointer",
                isAssistant
                  ? "border-secondary/40 bg-secondary text-secondary-foreground"
                  : "border-secondary/25 bg-secondary-soft text-secondary hover:border-secondary/50",
              )}
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>助理</span>
            </button>

            <button
              type="button"
              title="后台任务与定时计划"
              onClick={() => navigate("/tasks")}
              className={cn(
                "relative inline-flex h-8 items-center gap-1.5 rounded-full border px-2.5 text-xs transition-colors cursor-pointer",
                isTasks
                  ? "border-primary/40 bg-card text-primary"
                  : "border-transparent text-muted-foreground hover:border-border-strong hover:bg-card/70 hover:text-foreground",
              )}
            >
              <Activity className="h-4 w-4" />
              {activeTasks > 0 && (
                <span className="inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-secondary px-1 font-mono text-[10px] font-medium text-secondary-foreground">
                  {activeTasks}
                </span>
              )}
            </button>

            <button
              type="button"
              title="设置与运行日志"
              onClick={() => navigate("/settings")}
              className={cn(
                "inline-flex h-8 w-8 items-center justify-center rounded-full border transition-colors cursor-pointer",
                isSettingsOrLogs
                  ? "border-primary/40 bg-card text-primary"
                  : "border-transparent text-muted-foreground hover:border-border-strong hover:bg-card/70 hover:text-foreground",
              )}
            >
              <Settings className="h-4 w-4" />
            </button>
          </div>
        </div>
      </header>

      <main className="flex-1 px-12 py-12 lg:px-20 lg:py-16">
        <motion.div
          key={path}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={PAGE_TRANSITION}
          className="mx-auto w-full max-w-[1280px]"
        >
          {children}
        </motion.div>
      </main>
    </div>
  );
}
