import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Copy, Search, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { LogEntry } from "../../bindings/events";
import { SystemService } from "../../bindings/magpie/internal/app";
import type { Entry } from "../../bindings/magpie/internal/core/applog";
import { Button } from "../components/ui/button";
import { TableSkeleton } from "../components/ui/loading";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import { Switch } from "../components/ui/switch";
import { useDebouncedValue } from "../hooks/useDebouncedValue";
import { cn } from "../lib/utils";

const LEVELS = [
  { key: "", label: "全部" },
  { key: "info", label: "INFO" },
  { key: "warn", label: "WARN" },
  { key: "error", label: "ERROR" },
];

const MODULES = [
  { key: "", label: "全部模块" },
  { key: "system", label: "system" },
  { key: "scrape", label: "scrape" },
  { key: "site", label: "site" },
  { key: "library", label: "library" },
  { key: "organize", label: "organize" },
  { key: "acp", label: "acp" },
  { key: "mediaserver", label: "mediaserver" },
];

export default function LogsPage() {
  const navigate = useNavigate();
  const [entries, setEntries] = useState<Entry[]>([]);
  const [loading, setLoading] = useState(true);
  const [level, setLevel] = useState("");
  const [moduleName, setModuleName] = useState("");
  const [keyword, setKeyword] = useState("");
  const debouncedKeyword = useDebouncedValue(keyword, 150);
  const [autoScroll, setAutoScroll] = useState(true);
  const bottomRef = useRef<HTMLDivElement | null>(null);

  const loadLogs = useCallback(async () => {
    setLoading(true);
    try {
      const list = await SystemService.ListLogs("", "", "", 500);
      setEntries(list ?? []);
    } catch (err) {
      toast.error(`加载日志失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadLogs();
  }, [loadLogs]);

  useEffect(() => {
    const off = Events.On(LogEntry, (raw: { data?: unknown }) => {
      const item = (Array.isArray(raw.data) ? raw.data[0] : raw.data) as Entry | undefined;
      if (!item || !item.id) return;
      setEntries((prev) => {
        const next = [...prev, item];
        return next.length > 1000 ? next.slice(next.length - 1000) : next;
      });
    });
    return () => {
      off();
    };
  }, []);

  const filtered = useMemo(() => {
    const kw = debouncedKeyword.trim().toLowerCase();
    return entries.filter((e) => {
      if (level && e.level !== level) return false;
      if (moduleName && e.module !== moduleName) return false;
      if (kw && !e.message.toLowerCase().includes(kw) && !e.module.toLowerCase().includes(kw)) {
        return false;
      }
      return true;
    });
  }, [entries, level, moduleName, debouncedKeyword]);

  useEffect(() => {
    if (autoScroll) {
      bottomRef.current?.scrollIntoView({ behavior: "auto" });
    }
  }, [filtered.length, autoScroll]);

  const handleClear = async () => {
    try {
      await SystemService.ClearLogs();
      await loadLogs();
    } catch (err) {
      toast.error(`清空失败: ${String(err)}`);
    }
  };

  const handleCopy = async () => {
    const text = filtered
      .map((e) => `${e.timestamp} [${e.level.toUpperCase()}] [${e.module}] ${e.message}`)
      .join("\n");
    try {
      await navigator.clipboard.writeText(text);
      toast.success(`已复制 ${filtered.length} 条日志`);
    } catch {
      toast.error("复制失败");
    }
  };

  return (
    <div className="flex h-[calc(100dvh-11.5rem)] md:h-[calc(100dvh-10rem)] flex-col">
      {/* Header */}
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="flex items-baseline gap-4 sm:gap-5">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            日志
          </h1>
          <div className="inline-flex items-center rounded-full border border-border bg-surface p-0.5 text-xs">
            <button
              type="button"
              onClick={() => navigate("/settings")}
              className="rounded-full px-3 py-1 text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
            >
              偏好设置
            </button>
            <span className="rounded-full bg-card px-3 py-1 font-medium text-foreground shadow-2xs">
              运行日志
            </span>
          </div>
          <span className="font-mono text-xs text-muted-foreground tabular-nums">
            {filtered.length} / {entries.length}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-xs text-muted-foreground cursor-pointer">
            <Switch checked={autoScroll} onCheckedChange={setAutoScroll} />
            <span>自动滚动</span>
          </label>
          <Button
            variant="outline"
            size="sm"
            onClick={() => void handleCopy()}
            disabled={filtered.length === 0}
          >
            <Copy className="h-3.5 w-3.5" />
            复制
          </Button>
          <Button variant="outline" size="sm" onClick={() => void handleClear()}>
            <Trash2 className="h-3.5 w-3.5" />
            清空
          </Button>
        </div>
      </div>

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/60 py-3.5 text-xs">
        <div className="flex flex-wrap items-center gap-1.5">
          {LEVELS.map((lv) => {
            const active = level === lv.key;
            return (
              <button
                key={lv.key || "all"}
                type="button"
                onClick={() => setLevel(lv.key)}
                className={cn(
                  "rounded-full border px-3 py-1 font-mono text-[11px] transition-colors cursor-pointer",
                  active
                    ? "border-foreground bg-foreground text-background"
                    : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                )}
              >
                {lv.label}
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Select value={moduleName} onValueChange={setModuleName}>
            <SelectTrigger className="h-8 w-32 rounded-full font-mono text-xs">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {MODULES.map((m) => (
                <SelectItem key={m.key || "all"} value={m.key}>
                  {m.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <div className="relative w-52">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
            <input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="筛选关键词..."
              className="h-8 w-full rounded-full border border-border bg-transparent pl-8 pr-3 text-xs text-foreground outline-none transition-colors placeholder:text-muted-foreground/60 focus:border-foreground focus:bg-card"
            />
          </div>
        </div>
      </div>

      {/* Monospace Log Stream */}
      <div className="flex-1 overflow-y-auto py-3 font-mono text-xs">
        {loading && entries.length === 0 ? (
          <TableSkeleton rows={8} columns={4} label="加载运行日志..." />
        ) : filtered.length === 0 ? (
          <div className="py-24 text-center font-sans text-sm text-muted-foreground">暂无日志</div>
        ) : (
          <div className="divide-y divide-border/40">
            {filtered.map((entry) => (
              <div
                key={entry.id}
                className="flex items-baseline gap-3 py-1.5 leading-relaxed hover:bg-muted/25"
              >
                <span className="w-[82px] shrink-0 text-[11px] text-muted-foreground tabular-nums">
                  {entry.timestamp}
                </span>
                <span
                  className={cn(
                    "w-12 shrink-0 text-[10px] font-semibold uppercase",
                    entry.level === "error"
                      ? "text-destructive"
                      : entry.level === "warn"
                        ? "text-amber-600"
                        : "text-muted-foreground",
                  )}
                >
                  {entry.level}
                </span>
                <span className="w-20 shrink-0 truncate text-[11px] text-accent">
                  {entry.module}
                </span>
                <span className="min-w-0 flex-1 break-all text-foreground">{entry.message}</span>
              </div>
            ))}
            <div ref={bottomRef} />
          </div>
        )}
      </div>
    </div>
  );
}
