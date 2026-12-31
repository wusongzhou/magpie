import { useCallback, useEffect, useState } from "react";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import {
  FeedService,
  ScrapeService,
  type FeedDTO,
  type FeedItemDTO,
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

export default function FeedsPage() {
  const [feeds, setFeeds] = useState<FeedDTO[]>([]);
  const [items, setItems] = useState<FeedItemDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [fetchingId, setFetchingId] = useState<number | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [autoScrape, setAutoScrape] = useState(true);
  const [submitting, setSubmitting] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [feedList, itemList] = await Promise.all([
        FeedService.List(),
        FeedService.ListItems(0, 100),
      ]);
      setFeeds(feedList ?? []);
      setItems(itemList ?? []);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleCreate = async () => {
    if (!url.trim()) {
      toast.warning("请输入 RSS / Atom 地址");
      return;
    }
    setSubmitting(true);
    try {
      await FeedService.Create({
        name: name.trim(),
        url: url.trim(),
        autoScrape,
      });
      toast.success("已添加订阅");
      setName("");
      setUrl("");
      setCreateOpen(false);
      await loadAll();
    } catch (err) {
      toast.error(`添加失败: ${String(err)}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleFetch = async (f: FeedDTO) => {
    setFetchingId(f.id);
    try {
      const res = await FeedService.FetchNow(f.id);
      toast.success(
        `拉取完成：新增 ${res?.newItems ?? 0} 条，入队刮削 ${res?.queuedScrape ?? 0} 部`,
      );
      await loadAll();
    } catch (err) {
      toast.error(`拉取失败: ${String(err)}`);
      await loadAll();
    } finally {
      setFetchingId(null);
    }
  };

  const handleDelete = async (f: FeedDTO) => {
    try {
      await FeedService.Delete(f.id);
      toast.success(`已移除 ${f.name}`);
      await loadAll();
    } catch (err) {
      toast.error(`移除失败: ${String(err)}`);
    }
  };

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
        <div className="flex items-baseline gap-4 sm:gap-5">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            订阅
          </h1>
          <div className="font-mono text-xs text-muted-foreground tabular-nums">
            <span>{feeds.length} 源</span>
            <span className="mx-2 text-border-strong">/</span>
            <span>{items.length} 条目</span>
          </div>
        </div>
        <Button onClick={() => setCreateOpen(true)}>
          <Plus className="h-3.5 w-3.5" />
          添加订阅
        </Button>
      </div>

      <div className="mt-6">
        <Tabs defaultValue="feeds">
          <TabsList>
            <TabsTrigger value="feeds">订阅源 ({feeds.length})</TabsTrigger>
            <TabsTrigger value="items">发现记录 ({items.length})</TabsTrigger>
          </TabsList>

          <TabsContent value="feeds" className="pt-6">
            {loading && feeds.length === 0 ? (
              <TableSkeleton rows={4} columns={6} label="加载订阅源..." />
            ) : feeds.length === 0 ? (
              <div className="py-24 text-center">
                <p className="font-serif text-xl text-foreground">尚无订阅源</p>
                <button
                  type="button"
                  onClick={() => setCreateOpen(true)}
                  className="mt-3 text-sm text-accent hover:underline cursor-pointer"
                >
                  添加第一个 RSS / Atom 源 →
                </button>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>名称</TableHead>
                    <TableHead>地址</TableHead>
                    <TableHead className="w-24">自动刮削</TableHead>
                    <TableHead className="w-20">条目</TableHead>
                    <TableHead>最近状态</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {feeds.map((f) => (
                    <TableRow key={f.id}>
                      <TableCell className="font-medium">{f.name}</TableCell>
                      <TableCell className="max-w-[280px] truncate font-mono text-xs text-muted-foreground">
                        {f.url}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {f.autoScrape ? "开启" : "关闭"}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{f.itemCount}</TableCell>
                      <TableCell className="text-xs">
                        {f.lastError ? (
                          <span className="text-destructive">{f.lastError}</span>
                        ) : (
                          <span className="font-mono text-muted-foreground">
                            {f.lastFetchAt || "—"}
                          </span>
                        )}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="inline-flex items-center gap-3 text-xs">
                          <button
                            type="button"
                            disabled={fetchingId === f.id}
                            onClick={() => void handleFetch(f)}
                            className="text-foreground hover:text-accent cursor-pointer disabled:opacity-40"
                          >
                            {fetchingId === f.id ? "拉取中..." : "拉取"}
                          </button>
                          <button
                            type="button"
                            onClick={() => void handleDelete(f)}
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

          <TabsContent value="items" className="pt-6">
            {loading && items.length === 0 ? (
              <TableSkeleton rows={6} columns={4} label="加载发现记录..." />
            ) : items.length === 0 ? (
              <div className="py-20 text-center text-sm text-muted-foreground">暂无发现记录</div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-36">识别番号</TableHead>
                    <TableHead>标题</TableHead>
                    <TableHead className="w-44 text-right">时间</TableHead>
                    <TableHead className="w-20 text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((it) => (
                    <TableRow key={it.id}>
                      <TableCell className="font-mono text-xs font-medium text-accent">
                        {it.number || "—"}
                      </TableCell>
                      <TableCell className="text-sm">{it.title}</TableCell>
                      <TableCell className="text-right font-mono text-[11px] text-muted-foreground">
                        {it.createdAt}
                      </TableCell>
                      <TableCell className="text-right">
                        {it.number && (
                          <button
                            type="button"
                            onClick={() =>
                              void ScrapeService.ScrapeNumber({
                                metadataId: 0,
                                number: it.number,
                                sites: [],
                                forceRefetch: false,
                              }).then(() => toast.success(`已入队：${it.number}`))
                            }
                            className="text-xs text-foreground hover:text-accent cursor-pointer"
                          >
                            刮削
                          </button>
                        )}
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
            <DialogTitle>添加订阅</DialogTitle>
          </DialogHeader>
          <div className="space-y-4">
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">名称</label>
              <Input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="例如：新作发布"
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">订阅地址</label>
              <Input
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="RSS/Atom 地址，或 JavDB / JavBus 演员页地址"
                className="font-mono text-xs"
              />
            </div>
            <div className="flex items-center justify-between pt-1">
              <span className="text-sm">发现新番号自动入队刮削</span>
              <Switch checked={autoScrape} onCheckedChange={setAutoScrape} />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button onClick={() => void handleCreate()} disabled={submitting}>
              添加
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
