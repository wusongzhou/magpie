import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  ChevronDown,
  CloudDownload,
  Download,
  Heart,
  MoreHorizontal,
  Plus,
  Search,
  Trash2,
  Upload,
} from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { MetadataUpdated } from "../../bindings/events";
import {
  ActorService,
  MetadataService,
  ScrapeService,
  SystemService,
  type ActorItem,
  type DashboardStats,
  type MetadataItem,
  type SiteInfo,
  type UserTagStat,
} from "../../bindings/magpie/internal/app";
import { Button } from "../components/ui/button";
import { Checkbox } from "../components/ui/checkbox";
import { GallerySkeleton } from "../components/ui/loading";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { Textarea } from "../components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import { CONTENT_TYPES } from "../lib/constants";
import { SUBTLE_FADE } from "../lib/motion";
import { cn } from "../lib/utils";

export default function LibraryPage() {
  const navigate = useNavigate();

  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [items, setItems] = useState<MetadataItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const pageSize = 30;
  const [keyword, setKeyword] = useState("");
  const [contentType, setContentType] = useState("");
  const [actorFilter, setActorFilter] = useState("");
  const [actors, setActors] = useState<ActorItem[]>([]);
  const [sortBy, setSortBy] = useState("created_desc");
  const [activeUserTag, setActiveUserTag] = useState<string>("");
  const [onlyFavorite, setOnlyFavorite] = useState<boolean>(false);
  const [userTags, setUserTags] = useState<UserTagStat[]>([]);
  const [loading, setLoading] = useState(false);

  const [sites, setSites] = useState<SiteInfo[]>([]);
  const [createOpen, setCreateOpen] = useState(false);
  const [numbersInput, setNumbersInput] = useState("");
  const [scrapeNow, setScrapeNow] = useState(true);
  const [selectedSites, setSelectedSites] = useState<string[]>([]);
  const [showSitePicker, setShowSitePicker] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<MetadataItem | null>(null);
  const [transferring, setTransferring] = useState<"export" | "import" | null>(null);
  const [importConfirmOpen, setImportConfirmOpen] = useState(false);
  const [moreMenuOpen, setMoreMenuOpen] = useState(false);
  const moreMenuRef = useRef<HTMLDivElement | null>(null);
  const [actorMenuOpen, setActorMenuOpen] = useState(false);
  const [actorQuery, setActorQuery] = useState("");
  const actorMenuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!actorMenuOpen) return;
    const handleOutside = (e: MouseEvent) => {
      if (actorMenuRef.current && !actorMenuRef.current.contains(e.target as Node)) {
        setActorMenuOpen(false);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setActorMenuOpen(false);
    };
    document.addEventListener("mousedown", handleOutside);
    document.addEventListener("keydown", handleKey);
    return () => {
      document.removeEventListener("mousedown", handleOutside);
      document.removeEventListener("keydown", handleKey);
    };
  }, [actorMenuOpen]);

  useEffect(() => {
    if (!moreMenuOpen) return;
    const handleOutside = (e: MouseEvent) => {
      if (moreMenuRef.current && !moreMenuRef.current.contains(e.target as Node)) {
        setMoreMenuOpen(false);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMoreMenuOpen(false);
    };
    document.addEventListener("mousedown", handleOutside);
    document.addEventListener("keydown", handleKey);
    return () => {
      document.removeEventListener("mousedown", handleOutside);
      document.removeEventListener("keydown", handleKey);
    };
  }, [moreMenuOpen]);

  const loadData = useCallback(
    async (
      searchText: string,
      favOnly: boolean,
      uTag: string,
      ct: string,
      actorName: string,
      sort: string,
      pageNum: number,
    ) => {
      setLoading(true);
      try {
        const [dash, list, tagStats] = await Promise.all([
          SystemService.GetDashboardStats(),
          MetadataService.List({
            keyword: searchText,
            contentType: ct,
            actor: actorName,
            userTag: uTag,
            onlyFavorite: favOnly,
            sortBy: sort,
            page: pageNum,
            pageSize,
          }),
          MetadataService.ListUserTags(),
        ]);
        setStats(dash);
        setItems(list.items ?? []);
        setTotal(list.total);
        setUserTags(tagStats ?? []);
      } catch (err) {
        toast.error(`加载失败: ${String(err)}`);
      } finally {
        setLoading(false);
      }
    },
    [],
  );

  useEffect(() => {
    void loadData(keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, page);
  }, [loadData, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, page]);

  useEffect(() => {
    void (async () => {
      try {
        const list = await ScrapeService.ListSites();
        setSites(list ?? []);
      } catch (err) {
        console.error("Failed to list sites:", err);
      }
    })();
  }, []);

  useEffect(() => {
    void (async () => {
      try {
        const list = await ActorService.List("");
        setActors(list ?? []);
      } catch (err) {
        console.error("Failed to list actors:", err);
      }
    })();
  }, []);

  useEffect(() => {
    const off = Events.On(MetadataUpdated, () => {
      void loadData(keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, page);
    });
    return () => {
      off();
    };
  }, [keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, page, loadData]);

  const toggleSite = (name: string) => {
    setSelectedSites((prev) =>
      prev.includes(name) ? prev.filter((s) => s !== name) : [...prev, name],
    );
  };

  const handleSubmitNumbers = async () => {
    const lines = numbersInput
      .split(/[\r\n,;，；、]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (lines.length === 0) {
      toast.warning("请输入至少一个番号");
      return;
    }

    setSubmitting(true);
    try {
      if (scrapeNow) {
        const tasks = await ScrapeService.ScrapeBatch(lines, selectedSites, false);
        toast.success(`已入队 ${tasks?.length ?? lines.length} 项刮削`);
      } else {
        for (const num of lines) {
          await MetadataService.CreateStub(num);
        }
        toast.success(`已录入 ${lines.length} 项`);
      }
      setNumbersInput("");
      setCreateOpen(false);
      setPage(1);
      await loadData(keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, 1);
    } catch (err) {
      toast.error(`提交失败: ${String(err)}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleToggleFavorite = async (item: MetadataItem) => {
    try {
      const fav = await MetadataService.ToggleFavorite(item.id);
      toast.success(fav ? `已收藏 ${item.number}` : `已取消收藏 ${item.number}`);
      await loadData(keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, page);
    } catch (err) {
      toast.error(`操作失败: ${String(err)}`);
    }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    try {
      await MetadataService.Delete(deleteTarget.id);
      toast.success(`已删除 ${deleteTarget.number}`);
      setDeleteTarget(null);
      await loadData(keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, page);
    } catch (err) {
      toast.error(`删除失败: ${String(err)}`);
    }
  };

  const handleExport = async () => {
    if (transferring) return;
    setTransferring("export");
    try {
      const res = await MetadataService.ExportMetadata();
      if (!res) return;
      toast.success(`已导出 ${res.count} 条片库元数据到 ${res.file}`);
    } catch (err) {
      toast.error(`导出失败: ${String(err)}`);
    } finally {
      setTransferring(null);
    }
  };

  const handleImport = async () => {
    if (transferring) return;
    setTransferring("import");
    try {
      const res = await MetadataService.ImportMetadata();
      if (!res) {
        setImportConfirmOpen(false);
        return;
      }
      const skipped = res.skipped > 0 ? `，跳过 ${res.skipped} 条` : "";
      toast.success(`导入完成：新增 ${res.added} 条，更新 ${res.updated} 条${skipped}`);
      setImportConfirmOpen(false);
      setPage(1);
      await loadData(keyword, onlyFavorite, activeUserTag, contentType, actorFilter, sortBy, 1);
    } catch (err) {
      toast.error(`导入失败: ${String(err)}`);
    } finally {
      setTransferring(null);
    }
  };

  const filterActors = actors
    .filter((a) => a.filmCount > 0)
    .sort((a, b) => b.filmCount - a.filmCount || a.name.localeCompare(b.name));
  const actorMatches = filterActors.filter((a) => {
    const q = actorQuery.trim().toLowerCase();
    if (!q) return true;
    if (a.name.toLowerCase().includes(q)) return true;
    return (a.aliases ?? []).some((al) => al.toLowerCase().includes(q));
  });

  return (
    <div>
      {/* Swiss Editorial Masthead Row */}
      <div className="flex flex-wrap items-end justify-between gap-4 sm:gap-6 border-b border-border pb-6">
        <div className="flex items-baseline gap-4 sm:gap-5">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            片库
          </h1>
          <div className="font-mono text-xs text-muted-foreground tabular-nums">
            <span>{stats?.metadataCount ?? 0} 卷</span>
            <span className="mx-2 text-border-strong">/</span>
            <span>{stats?.mediaFileCount ?? 0} 本地</span>
            <span className="mx-2 text-border-strong">/</span>
            <span>{stats?.libraryCount ?? 0} 媒体库</span>
          </div>
        </div>

        <div className="flex w-full sm:w-auto items-center gap-2 sm:gap-3">
          <div className="relative flex-1 sm:flex-none sm:w-64">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
            <input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  setPage(1);
                  void loadData(
                    keyword,
                    onlyFavorite,
                    activeUserTag,
                    contentType,
                    actorFilter,
                    sortBy,
                    1,
                  );
                }
              }}
              placeholder="检索番号或片名..."
              className="h-9 w-full rounded-full border border-border bg-transparent pl-9 pr-4 text-sm text-foreground outline-none transition-colors placeholder:text-muted-foreground/60 focus:border-foreground focus:bg-card"
            />
          </div>
          <Button onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" />
            录入
          </Button>
          <div ref={moreMenuRef} className="relative">
            <Button
              variant="outline"
              size="sm"
              className="h-9 w-9 px-0"
              title="更多操作"
              onClick={() => setMoreMenuOpen((v) => !v)}
              disabled={transferring !== null}
            >
              <MoreHorizontal className="h-4 w-4" />
            </Button>
            <AnimatePresence>
              {moreMenuOpen && (
                <motion.div
                  initial={{ opacity: 0, y: 4, scale: 0.98 }}
                  animate={{ opacity: 1, y: 0, scale: 1 }}
                  exit={{ opacity: 0, y: 4, scale: 0.98 }}
                  transition={SUBTLE_FADE}
                  className="absolute right-0 top-10 z-50 w-40 rounded-lg border border-border-strong bg-card p-1 shadow-lg"
                >
                  <button
                    type="button"
                    onClick={() => {
                      setMoreMenuOpen(false);
                      void handleExport();
                    }}
                    disabled={transferring !== null}
                    className="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-xs text-foreground transition-colors hover:bg-surface cursor-pointer disabled:opacity-50"
                  >
                    <Download className="h-3.5 w-3.5 text-muted-foreground" />
                    <span>{transferring === "export" ? "导出中..." : "导出片库"}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setMoreMenuOpen(false);
                      setImportConfirmOpen(true);
                    }}
                    disabled={transferring !== null}
                    className="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-xs text-foreground transition-colors hover:bg-surface cursor-pointer disabled:opacity-50"
                  >
                    <Upload className="h-3.5 w-3.5 text-muted-foreground" />
                    <span>{transferring === "import" ? "导入中..." : "导入片库"}</span>
                  </button>
                </motion.div>
              )}
            </AnimatePresence>
          </div>
        </div>
      </div>

      {/* Quiet Filter & Sort Bar */}
      <div className="mt-5 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => {
              setPage(1);
              setOnlyFavorite(false);
              setActiveUserTag("");
            }}
            className={cn(
              "rounded-full border px-3 py-1 transition-colors cursor-pointer",
              !onlyFavorite && !activeUserTag
                ? "border-foreground bg-foreground text-primary-foreground"
                : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
            )}
          >
            全部
          </button>
          <button
            type="button"
            onClick={() => {
              setPage(1);
              setOnlyFavorite(true);
              setActiveUserTag("");
            }}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 transition-colors cursor-pointer",
              onlyFavorite
                ? "border-accent bg-accent/12 text-accent"
                : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
            )}
          >
            <Heart className={cn("h-3 w-3", onlyFavorite && "fill-current")} />
            收藏
          </button>
          {userTags
            .filter((t) => t.name !== "收藏")
            .map((t) => {
              const active = activeUserTag === t.name;
              return (
                <button
                  key={t.name}
                  type="button"
                  onClick={() => {
                    setPage(1);
                    setOnlyFavorite(false);
                    setActiveUserTag(active ? "" : t.name);
                  }}
                  className={cn(
                    "rounded-full border px-3 py-1 transition-colors cursor-pointer",
                    active
                      ? "border-accent bg-accent/12 text-accent"
                      : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                  )}
                >
                  {t.name} <span className="font-mono opacity-60">{t.count}</span>
                </button>
              );
            })}
        </div>

        <div className="flex flex-wrap items-center gap-2 w-full sm:w-auto">
          <div ref={actorMenuRef} className="relative">
            <button
              type="button"
              onClick={() => setActorMenuOpen((v) => !v)}
              className={cn(
                "inline-flex h-8 w-32 items-center justify-between gap-2 rounded-full border px-3 text-xs transition-colors cursor-pointer",
                actorFilter
                  ? "border-foreground bg-foreground text-primary-foreground"
                  : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
              )}
            >
              <span className="truncate">{actorFilter || "全部演员"}</span>
              <ChevronDown className="h-3.5 w-3.5 shrink-0 opacity-70" />
            </button>
            {actorMenuOpen && (
              <div className="absolute left-0 sm:left-auto sm:right-0 top-10 z-50 w-56 rounded-xl border border-border-strong bg-card p-1 shadow-xl">
                <div className="p-1">
                  <input
                    value={actorQuery}
                    onChange={(e) => setActorQuery(e.target.value)}
                    placeholder="搜索演员..."
                    autoFocus
                    className="h-8 w-full rounded-lg border border-border bg-surface/60 px-2.5 text-xs text-foreground outline-none placeholder:text-muted-foreground/60 focus:border-foreground"
                  />
                </div>
                <div className="max-h-64 overflow-y-auto">
                  <button
                    type="button"
                    onClick={() => {
                      setPage(1);
                      setActorFilter("");
                      setActorMenuOpen(false);
                      setActorQuery("");
                    }}
                    className={cn(
                      "flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs transition-colors cursor-pointer hover:bg-surface",
                      !actorFilter ? "text-foreground font-medium" : "text-muted-foreground",
                    )}
                  >
                    全部演员
                  </button>
                  {actorMatches.map((a) => (
                    <button
                      key={a.id}
                      type="button"
                      onClick={() => {
                        setPage(1);
                        setActorFilter(a.name);
                        setActorMenuOpen(false);
                        setActorQuery("");
                      }}
                      className={cn(
                        "flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs transition-colors cursor-pointer hover:bg-surface",
                        actorFilter === a.name
                          ? "text-foreground font-medium"
                          : "text-muted-foreground",
                      )}
                    >
                      <span className="truncate">{a.name}</span>
                      <span className="shrink-0 font-mono text-[10px] opacity-70">
                        {a.filmCount}
                      </span>
                    </button>
                  ))}
                  {actorMatches.length === 0 && (
                    <div className="px-2.5 py-3 text-center text-xs text-muted-foreground">
                      无匹配演员
                    </div>
                  )}
                </div>
              </div>
            )}
          </div>
          <Select
            value={contentType}
            onValueChange={(value) => {
              setPage(1);
              setContentType(value);
            }}
          >
            <SelectTrigger className="h-8 w-28 rounded-full text-xs">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="">全部类型</SelectItem>
              {CONTENT_TYPES.map((ct) => (
                <SelectItem key={ct.key} value={ct.key}>
                  {ct.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select
            value={sortBy}
            onValueChange={(value) => {
              setPage(1);
              setSortBy(value);
            }}
          >
            <SelectTrigger className="h-8 w-28 rounded-full text-xs">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="created_desc">最新录入</SelectItem>
              <SelectItem value="release_desc">发行日期</SelectItem>
              <SelectItem value="number_asc">番号排序</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      {/* Curatorial Gallery Grid */}
      {loading && items.length === 0 ? (
        <GallerySkeleton count={10} />
      ) : items.length === 0 ? (
        <div className="flex flex-col items-center justify-center py-28 text-center">
          <p className="font-serif text-2xl font-normal text-foreground">
            {total === 0 ? "尚无收录" : "无匹配条目"}
          </p>
          {total === 0 && (
            <button
              type="button"
              onClick={() => setCreateOpen(true)}
              className="mt-4 text-sm text-accent underline-offset-4 hover:underline cursor-pointer"
            >
              录入第一个番号 →
            </button>
          )}
        </div>
      ) : (
        <div className="mt-10 grid grid-cols-2 gap-6 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 lg:gap-8">
          {items.map((item) => {
            const imgSrc = item.posterLocalUrl || item.thumbLocalUrl;
            const year = item.releaseDate ? item.releaseDate.slice(0, 4) : "";
            return (
              <motion.article
                key={item.id}
                whileHover={{ y: -2 }}
                transition={SUBTLE_FADE}
                className="group flex flex-col"
              >
                <div
                  onClick={() => navigate(`/metadata/${item.id}`)}
                  className="relative aspect-[3/4] w-full cursor-pointer overflow-hidden rounded-lg border border-border bg-muted transition-colors duration-200 group-hover:border-border-strong"
                >
                  {imgSrc ? (
                    <img
                      src={imgSrc}
                      alt={item.number}
                      loading="lazy"
                      className="h-full w-full object-cover transition-transform duration-500 ease-out group-hover:scale-[1.02]"
                    />
                  ) : (
                    <div className="flex h-full w-full flex-col items-center justify-center bg-[radial-gradient(circle_at_30%_20%,var(--accent-soft),transparent_60%)] p-4">
                      <span className="font-mono text-sm font-medium tracking-wider text-foreground">
                        {item.number}
                      </span>
                    </div>
                  )}

                  {/* Subtle local file indicator badge */}
                  {item.mediaFileCount > 0 && (
                    <span
                      title={`${item.mediaFileCount} 个本地视频`}
                      className="absolute bottom-2.5 left-2.5 inline-flex items-center gap-1.5 rounded-full border border-primary/20 bg-primary/90 px-2 py-0.5 font-mono text-[10px] font-medium text-primary-foreground backdrop-blur-sm"
                    >
                      <span className="h-1.5 w-1.5 rounded-full bg-emerald-300" />
                      {item.mediaFileCount}
                    </span>
                  )}

                  {/* Hover-only minimal actions */}
                  <div
                    onClick={(e) => e.stopPropagation()}
                    className={cn(
                      "absolute right-2 top-2 flex items-center gap-1 transition-opacity duration-150",
                      item.isFavorite ? "opacity-100" : "opacity-0 group-hover:opacity-100",
                    )}
                  >
                    <button
                      type="button"
                      title={item.isFavorite ? "取消收藏" : "收藏"}
                      onClick={() => void handleToggleFavorite(item)}
                      className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-background/90 text-foreground backdrop-blur-sm transition-colors hover:bg-background cursor-pointer"
                    >
                      <Heart
                        className={cn(
                          "h-3.5 w-3.5",
                          item.isFavorite ? "fill-accent text-accent" : "text-muted-foreground",
                        )}
                      />
                    </button>
                    <button
                      type="button"
                      title="刮削"
                      onClick={() =>
                        void ScrapeService.ScrapeNumber({
                          metadataId: item.id,
                          number: item.number,
                          sites: [],
                          forceRefetch: false,
                        }).then(() => toast.success(`已入队：${item.number}`))
                      }
                      className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-background/90 text-foreground backdrop-blur-sm transition-colors hover:bg-background cursor-pointer"
                    >
                      <CloudDownload className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      title="删除"
                      onClick={() => setDeleteTarget(item)}
                      className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-background/90 text-muted-foreground backdrop-blur-sm transition-colors hover:bg-background hover:text-destructive cursor-pointer"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>

                {/* Editorial Caption */}
                <div
                  onClick={() => navigate(`/metadata/${item.id}`)}
                  className="mt-3 cursor-pointer space-y-1"
                >
                  <div className="flex items-baseline justify-between gap-2">
                    <span className="font-mono text-xs font-medium text-accent">{item.number}</span>
                    <span className="font-mono text-[11px] text-muted-foreground">
                      {item.contentType && item.contentType !== "censored"
                        ? `${item.contentType}${year ? ` · ${year}` : ""}`
                        : year}
                    </span>
                  </div>
                  <h2 className="line-clamp-2 text-[13px] font-normal leading-snug text-foreground">
                    {item.title && item.title !== item.number ? item.title : "—"}
                  </h2>
                  {item.studio && (
                    <p className="truncate text-[11px] text-muted-foreground">{item.studio}</p>
                  )}
                </div>
              </motion.article>
            );
          })}
        </div>
      )}

      {/* Swiss Pagination */}
      {total > pageSize && (
        <div className="mt-12 flex items-center justify-between border-t border-border pt-6 text-xs text-muted-foreground">
          <span className="font-mono tabular-nums">
            第 {page} / {Math.ceil(total / pageSize)} 页 · 共 {total} 卷
          </span>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              上一页
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={page * pageSize >= total}
              onClick={() => setPage((p) => p + 1)}
            >
              下一页
            </Button>
          </div>
        </div>
      )}

      {/* Create / Scrape Dialog */}
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>录入番号</DialogTitle>
          </DialogHeader>

          <div className="space-y-4">
            <Textarea
              rows={4}
              value={numbersInput}
              onChange={(e) => setNumbersInput(e.target.value)}
              onKeyDown={(e) => {
                if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && !submitting) {
                  e.preventDefault();
                  void handleSubmitNumbers();
                }
              }}
              placeholder={"每行一个番号（支持大小写、无横杠或 — 等符号）\nSSIS-001\nabp123"}
              className="font-mono"
              autoFocus
            />

            <label className="flex items-center gap-2.5 text-sm text-foreground cursor-pointer">
              <Checkbox checked={scrapeNow} onCheckedChange={(v) => setScrapeNow(v === true)} />
              <span>提交后立即刮削</span>
            </label>

            {scrapeNow && sites.length > 0 && (
              <div className="space-y-2.5">
                <button
                  type="button"
                  onClick={() => setShowSitePicker((v) => !v)}
                  className="text-xs text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
                >
                  {selectedSites.length > 0
                    ? `已指定 ${selectedSites.length} 个站点`
                    : "指定站点（默认按番号自动路由）"}
                  {showSitePicker || selectedSites.length > 0 ? " ▾" : " ▸"}
                </button>
                {(showSitePicker || selectedSites.length > 0) && (
                  <div className="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto pt-1">
                    {sites.map((s) => {
                      const active = selectedSites.includes(s.name);
                      return (
                        <button
                          key={s.name}
                          type="button"
                          onClick={() => toggleSite(s.name)}
                          className={cn(
                            "rounded-full border px-2.5 py-1 text-xs transition-colors cursor-pointer",
                            active
                              ? "border-accent bg-accent/12 text-accent"
                              : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                          )}
                        >
                          {s.displayName}
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            )}
          </div>

          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button onClick={() => void handleSubmitNumbers()} disabled={submitting}>
              {scrapeNow ? "开始刮削" : "仅录入"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <Dialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>删除 {deleteTarget?.number}</DialogTitle>
            <DialogDescription>仅移除数据库条目，磁盘视频文件不受影响。</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)}>
              取消
            </Button>
            <Button variant="destructive" onClick={() => void confirmDelete()}>
              删除
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Import Confirm Dialog */}
      <Dialog
        open={importConfirmOpen}
        onOpenChange={(open) => {
          if (!open && transferring === null) setImportConfirmOpen(false);
        }}
      >
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>导入片库元数据</DialogTitle>
            <DialogDescription>
              选择一个由 Magpie 导出的 JSON
              文件。番号、内容类型和片商一致的已有条目会被文件中的元数据覆盖（含用户标签），不存在的条目将新增。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setImportConfirmOpen(false)}
              disabled={transferring !== null}
            >
              取消
            </Button>
            <Button onClick={() => void handleImport()} disabled={transferring !== null}>
              {transferring === "import" ? "导入中..." : "选择文件并导入"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
