import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Plus, ScrollText } from "lucide-react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { TaskUpdated } from "../../bindings/events";
import {
  ScheduleService,
  TaskService,
  type ScheduleItem,
  type TaskItem,
} from "../../bindings/magpie/internal/app";
import { Button } from "../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { Input } from "../components/ui/input";
import { TableSkeleton } from "../components/ui/loading";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import { Switch } from "../components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../components/ui/tabs";
import { cn } from "../lib/utils";

function statusDotClass(status: string) {
  switch (status) {
    case "succeeded":
      return "bg-emerald-700";
    case "running":
      return "bg-secondary animate-pulse";
    case "failed":
      return "bg-destructive";
    default:
      return "bg-muted-foreground/50";
  }
}

const KIND_LABELS: Record<string, string> = {
  feed_fetch_all: "拉取全部 RSS 订阅",
  library_scan_all: "扫描全部媒体库",
  cleanup_resources: "清理未引用图片缓存",
};

const CRON_PRESETS = [
  { label: "每小时", expr: "0 * * * *" },
  { label: "每 6 小时", expr: "0 */6 * * *" },
  { label: "每天 03:00", expr: "0 3 * * *" },
  { label: "每周日 04:00", expr: "0 4 * * 0" },
];

export default function TasksPage() {
  const navigate = useNavigate();
  const [tasks, setTasks] = useState<TaskItem[]>([]);
  const [schedules, setSchedules] = useState<ScheduleItem[]>([]);
  const [loading, setLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [schedName, setSchedName] = useState("");
  const [schedKind, setSchedKind] = useState("feed_fetch_all");
  const [schedCron, setSchedCron] = useState("0 */6 * * *");
  const [submitting, setSubmitting] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [taskList, schedList] = await Promise.all([
        TaskService.List(100),
        ScheduleService.List(),
      ]);
      setTasks(taskList ?? []);
      setSchedules(schedList ?? []);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useEffect(() => {
    const off = Events.On(TaskUpdated, (event: { data?: unknown }) => {
      const raw = Array.isArray(event.data) ? event.data[0] : event.data;
      const updated = raw as TaskItem | undefined;
      if (!updated || typeof updated.id !== "number") {
        void loadAll();
        return;
      }
      setTasks((prev) => {
        const idx = prev.findIndex((t) => t.id === updated.id);
        if (idx >= 0) {
          const next = [...prev];
          next[idx] = updated;
          return next;
        }
        return [updated, ...prev];
      });
    });
    return () => {
      off();
    };
  }, [loadAll]);

  const handleClearCompleted = async () => {
    try {
      await TaskService.ClearCompleted();
      toast.success("已清理");
      await loadAll();
    } catch (err) {
      toast.error(`清理失败: ${String(err)}`);
    }
  };

  const handleCreateSchedule = async () => {
    setSubmitting(true);
    try {
      await ScheduleService.Create({
        name: schedName.trim() || KIND_LABELS[schedKind] || schedKind,
        kind: schedKind,
        cronExpr: schedCron.trim(),
        enabled: true,
      });
      toast.success("已添加定时任务");
      setSchedName("");
      setCreateOpen(false);
      await loadAll();
    } catch (err) {
      toast.error(String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleToggleSchedule = async (item: ScheduleItem, enabled: boolean) => {
    try {
      await ScheduleService.Toggle(item.id, enabled);
      await loadAll();
    } catch (err) {
      toast.error(`更新失败: ${String(err)}`);
    }
  };

  const handleRunSchedule = async (item: ScheduleItem) => {
    try {
      const res = await ScheduleService.RunNow(item.id);
      toast.success(res || "已执行");
      await loadAll();
    } catch (err) {
      toast.error(`执行失败: ${String(err)}`);
      await loadAll();
    }
  };

  const handleDeleteSchedule = async (item: ScheduleItem) => {
    try {
      await ScheduleService.Delete(item.id);
      toast.success(`已移除 ${item.name}`);
      await loadAll();
    } catch (err) {
      toast.error(`删除失败: ${String(err)}`);
    }
  };

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
        <div className="flex items-baseline gap-4 sm:gap-5">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            任务
          </h1>
          <div className="font-mono text-xs text-muted-foreground tabular-nums">
            <span>{tasks.length} 队列</span>
            <span className="mx-2 text-border-strong">/</span>
            <span>{schedules.length} 定时</span>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" size="sm" onClick={() => navigate("/logs")}>
            <ScrollText className="h-3.5 w-3.5" />
            运行日志
          </Button>
          <Button variant="outline" size="sm" onClick={() => void handleClearCompleted()}>
            清理已完成
          </Button>
          <Button variant="outline" size="sm" onClick={() => void loadAll()} disabled={loading}>
            刷新
          </Button>
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" />
            新建定时
          </Button>
        </div>
      </div>

      <div className="mt-6">
        <Tabs defaultValue="queue">
          <TabsList>
            <TabsTrigger value="queue">执行队列 ({tasks.length})</TabsTrigger>
            <TabsTrigger value="schedules">定时任务 ({schedules.length})</TabsTrigger>
          </TabsList>

          <TabsContent value="queue" className="pt-6">
            {loading && tasks.length === 0 ? (
              <TableSkeleton rows={6} columns={6} label="加载任务队列..." />
            ) : tasks.length === 0 ? (
              <div className="py-24 text-center font-serif text-xl text-muted-foreground">
                暂无任务
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-16">ID</TableHead>
                    <TableHead className="w-24">类型</TableHead>
                    <TableHead className="w-28">状态</TableHead>
                    <TableHead className="w-36">进度</TableHead>
                    <TableHead>摘要</TableHead>
                    <TableHead className="w-56">错误</TableHead>
                    <TableHead className="w-44 text-right">时间</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {tasks.map((task) => (
                    <TableRow key={task.id}>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        #{task.id}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{task.kind}</TableCell>
                      <TableCell>
                        <span className="inline-flex items-center gap-2 text-xs">
                          <span
                            className={cn("h-1.5 w-1.5 rounded-full", statusDotClass(task.status))}
                          />
                          <span>{task.status}</span>
                        </span>
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2">
                          <div className="h-[2px] flex-1 overflow-hidden bg-border">
                            <div
                              className={cn(
                                "h-full transition-all duration-300",
                                task.status === "failed" ? "bg-destructive" : "bg-accent",
                              )}
                              style={{ width: `${Math.min(100, Math.max(0, task.progress))}%` }}
                            />
                          </div>
                          <span className="w-8 text-right font-mono text-[11px] text-muted-foreground">
                            {task.progress}%
                          </span>
                        </div>
                      </TableCell>
                      <TableCell className="text-sm">{task.message}</TableCell>
                      <TableCell>
                        {task.error ? (
                          <span
                            title={task.error}
                            className="block max-w-[200px] truncate text-xs text-destructive"
                          >
                            {task.error}
                          </span>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </TableCell>
                      <TableCell className="text-right font-mono text-[11px] text-muted-foreground">
                        {task.updatedAt}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </TabsContent>

          <TabsContent value="schedules" className="pt-6">
            {schedules.length === 0 ? (
              <div className="py-24 text-center">
                <p className="font-serif text-xl text-foreground">尚无定时任务</p>
                <button
                  type="button"
                  onClick={() => setCreateOpen(true)}
                  className="mt-3 text-sm text-accent hover:underline cursor-pointer"
                >
                  创建第一个定时任务 →
                </button>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>名称</TableHead>
                    <TableHead>动作</TableHead>
                    <TableHead className="w-32">Cron</TableHead>
                    <TableHead className="w-20">启用</TableHead>
                    <TableHead>最近结果</TableHead>
                    <TableHead className="w-44">下次执行</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {schedules.map((sc) => (
                    <TableRow key={sc.id}>
                      <TableCell className="font-medium">{sc.name}</TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {KIND_LABELS[sc.kind] ?? sc.kind}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{sc.cronExpr}</TableCell>
                      <TableCell>
                        <Switch
                          checked={sc.enabled}
                          onCheckedChange={(v) => void handleToggleSchedule(sc, v)}
                        />
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {sc.lastResult || "—"}
                      </TableCell>
                      <TableCell className="font-mono text-[11px] text-muted-foreground">
                        {sc.nextRunAt || "—"}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="inline-flex items-center gap-3 text-xs">
                          <button
                            type="button"
                            onClick={() => void handleRunSchedule(sc)}
                            className="text-foreground hover:text-accent cursor-pointer"
                          >
                            执行
                          </button>
                          <button
                            type="button"
                            onClick={() => void handleDeleteSchedule(sc)}
                            className="text-muted-foreground hover:text-destructive cursor-pointer"
                          >
                            移除
                          </button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </TabsContent>
        </Tabs>
      </div>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>新建定时任务</DialogTitle>
          </DialogHeader>
          <div className="space-y-4">
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">名称</label>
              <Input
                value={schedName}
                onChange={(e) => setSchedName(e.target.value)}
                placeholder="留空默认使用动作名"
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">动作</label>
              <Select value={schedKind} onValueChange={setSchedKind}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(KIND_LABELS).map(([kind, label]) => (
                    <SelectItem key={kind} value={kind}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">
                Cron 表达式（分 时 日 月 周）
              </label>
              <Input
                value={schedCron}
                onChange={(e) => setSchedCron(e.target.value)}
                className="font-mono"
              />
              <div className="mt-2 flex flex-wrap gap-1.5">
                {CRON_PRESETS.map((p) => (
                  <button
                    key={p.expr}
                    type="button"
                    onClick={() => setSchedCron(p.expr)}
                    className="rounded-full border border-border px-2.5 py-0.5 text-[11px] text-muted-foreground hover:border-border-strong hover:text-foreground cursor-pointer"
                  >
                    {p.label}
                  </button>
                ))}
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button onClick={() => void handleCreateSchedule()} disabled={submitting}>
              创建
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
