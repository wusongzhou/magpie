import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import {
  ArrowLeft,
  FolderOpen,
  Heart,
  Lock,
  MoreHorizontal,
  Pencil,
  Play,
  Unlock,
} from "lucide-react";
import { toast } from "sonner";
import { CONTENT_TYPES } from "../lib/constants";
import { cn } from "../lib/utils";
import { Events } from "@wailsio/runtime";
import { MetadataUpdated } from "../../bindings/events";
import {
  LibraryService,
  MetadataService,
  ScrapeService,
  type MetadataDetail,
  type MetadataItem,
  type RawSourceSnapshot,
  type UpdateMetadataRequest,
} from "../../bindings/magpie/internal/app";
import { Button } from "../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { Input, Textarea } from "../components/ui/input";
import { PageLoading } from "../components/ui/loading";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../components/ui/tabs";
import { TagInput } from "../components/ui/tag-input";

const ALL_LOCKABLE_FIELDS = [
  "title",
  "original_title",
  "release_date",
  "runtime",
  "plot",
  "studio",
  "publisher",
  "series",
  "director",
  "actors",
  "tags",
  "poster",
  "thumb",
  "extrafanart",
  "score",
];

interface EditFormState {
  title: string;
  originalTitle: string;
  releaseDate: string;
  runtime: number;
  studio: string;
  publisher: string;
  series: string;
  director: string;
  actors: string[];
  tags: string[];
  plot: string;
}

function emptyUpdateReq(): UpdateMetadataRequest {
  return {
    contentType: null,
    title: null,
    originalTitle: null,
    releaseDate: null,
    runtime: null,
    plot: null,
    studio: null,
    publisher: null,
    series: null,
    director: null,
    actors: null,
    tags: null,
  };
}

export default function DetailPage() {
  const { id } = useParams<{ id: string }>();
  const numericId = Number(id);
  const navigate = useNavigate();

  const [detail, setDetail] = useState<MetadataDetail | null>(null);
  const [siblings, setSiblings] = useState<MetadataItem[]>([]);
  const [variantOpen, setVariantOpen] = useState(false);
  const [variantType, setVariantType] = useState("uncensored");
  const [variantStudio, setVariantStudio] = useState("");
  const [creatingVariant, setCreatingVariant] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);
  const [userTags, setUserTags] = useState<string[]>([]);
  const [editing, setEditing] = useState(false);
  const [activeTab, setActiveTab] = useState<string>("overview");
  const [moreMenuOpen, setMoreMenuOpen] = useState(false);
  const moreMenuRef = useRef<HTMLDivElement | null>(null);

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

  useEffect(() => {
    setEditing(false);
    setActiveTab("overview");
  }, [numericId]);

  const [form, setForm] = useState<EditFormState>({
    title: "",
    originalTitle: "",
    releaseDate: "",
    runtime: 0,
    studio: "",
    publisher: "",
    series: "",
    director: "",
    actors: [],
    tags: [],
    plot: "",
  });

  const syncForm = useCallback((d: MetadataDetail) => {
    setForm({
      title: d.item.title,
      originalTitle: d.item.originalTitle,
      releaseDate: d.item.releaseDate,
      runtime: d.item.runtime,
      studio: d.item.studio,
      publisher: d.item.publisher,
      series: d.item.series,
      director: d.item.director,
      actors: d.item.actors ?? [],
      tags: d.item.tags ?? [],
      plot: d.item.plot,
    });
    setUserTags(d.item.userTags ?? []);
  }, []);

  const loadDetail = useCallback(async () => {
    if (!Number.isFinite(numericId) || numericId <= 0) return;
    setLoading(true);
    try {
      const res = await MetadataService.GetByID(numericId);
      if (res) {
        setDetail(res);
        syncForm(res);
        const sameNum = await MetadataService.ListByNumber(res.item.number);
        setSiblings(sameNum ?? []);
      }
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, [numericId, syncForm]);

  useEffect(() => {
    void loadDetail();
  }, [loadDetail]);

  useEffect(() => {
    const off = Events.On(MetadataUpdated, (event: { data?: unknown }) => {
      const updatedId = Array.isArray(event.data) ? event.data[0] : event.data;
      if (Number(updatedId) === numericId) {
        void loadDetail();
      }
    });
    return () => {
      off();
    };
  }, [numericId, loadDetail]);

  const lockedSet = useMemo(
    () => new Set(detail?.item.lockedFields ?? []),
    [detail?.item.lockedFields],
  );

  const toggleLock = async (field: string) => {
    if (!detail) return;
    const next = new Set(lockedSet);
    if (next.has(field)) next.delete(field);
    else next.add(field);
    try {
      const updated = await MetadataService.SetLockedFields(detail.item.id, Array.from(next));
      if (updated) setDetail(updated);
    } catch (err) {
      toast.error(`操作失败: ${String(err)}`);
    }
  };

  const setAllLocks = async (lockAll: boolean) => {
    if (!detail) return;
    try {
      const updated = await MetadataService.SetLockedFields(
        detail.item.id,
        lockAll ? ALL_LOCKABLE_FIELDS : [],
      );
      if (updated) {
        setDetail(updated);
        toast.success(lockAll ? "已全部锁定" : "已全部解锁");
      }
    } catch (err) {
      toast.error(`操作失败: ${String(err)}`);
    }
  };

  const handleSave = async () => {
    if (!detail) return;
    const item = detail.item;
    const req = emptyUpdateReq();
    let changed = false;

    if (form.title !== item.title) {
      req.title = form.title;
      changed = true;
    }
    if (form.originalTitle !== item.originalTitle) {
      req.originalTitle = form.originalTitle;
      changed = true;
    }
    if (form.releaseDate !== item.releaseDate) {
      req.releaseDate = form.releaseDate;
      changed = true;
    }
    if ((form.runtime || 0) !== item.runtime) {
      req.runtime = form.runtime || 0;
      changed = true;
    }
    if (form.studio !== item.studio) {
      req.studio = form.studio;
      changed = true;
    }
    if (form.publisher !== item.publisher) {
      req.publisher = form.publisher;
      changed = true;
    }
    if (form.series !== item.series) {
      req.series = form.series;
      changed = true;
    }
    if (form.director !== item.director) {
      req.director = form.director;
      changed = true;
    }
    if (form.plot !== item.plot) {
      req.plot = form.plot;
      changed = true;
    }
    if (JSON.stringify(form.actors) !== JSON.stringify(item.actors ?? [])) {
      req.actors = form.actors;
      changed = true;
    }
    if (JSON.stringify(form.tags) !== JSON.stringify(item.tags ?? [])) {
      req.tags = form.tags;
      changed = true;
    }

    if (!changed) {
      toast.info("未发现变更");
      return;
    }

    setSaving(true);
    try {
      const updated = await MetadataService.UpdateFields(detail.item.id, req);
      if (updated) {
        setDetail(updated);
        syncForm(updated);
        setEditing(false);
        toast.success("已保存并锁定变更字段");
      }
    } catch (err) {
      toast.error(`保存失败: ${String(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const handleCancelEdit = () => {
    if (detail) syncForm(detail);
    setEditing(false);
  };

  const handleScrape = async (forceRefetch: boolean) => {
    if (!detail) return;
    try {
      await ScrapeService.ScrapeNumber({
        metadataId: detail.item.id,
        number: detail.item.number,
        sites: [],
        forceRefetch,
      });
      toast.success(forceRefetch ? "已提交强制重抓" : "已提交刮削任务");
    } catch (err) {
      toast.error(`提交失败: ${String(err)}`);
    }
  };

  const handleCreateVariant = async () => {
    if (!detail) return;
    setCreatingVariant(true);
    try {
      const created = await MetadataService.CreateVariant(
        detail.item.number,
        variantType,
        variantStudio.trim(),
      );
      if (created) {
        toast.success(`已新建同号条目 #${created.id}`);
        setVariantOpen(false);
        setVariantStudio("");
        navigate(`/metadata/${created.id}`);
      }
    } catch (err) {
      toast.error(`创建失败: ${String(err)}`);
    } finally {
      setCreatingVariant(false);
    }
  };

  const handleReaggregate = async () => {
    if (!detail) return;
    try {
      const updated = await ScrapeService.Reaggregate(detail.item.id);
      if (updated) {
        setDetail(updated);
        syncForm(updated);
        toast.success("已完成离线重聚合");
      }
    } catch (err) {
      toast.error(`重聚合失败: ${String(err)}`);
    }
  };

  const handleDelete = async () => {
    if (!detail) return;
    try {
      await MetadataService.Delete(detail.item.id);
      toast.success(`已删除 ${detail.item.number}`);
      navigate("/");
    } catch (err) {
      toast.error(`删除失败: ${String(err)}`);
    }
  };

  const handleToggleFavorite = async () => {
    if (!detail) return;
    try {
      const fav = await MetadataService.ToggleFavorite(detail.item.id);
      toast.success(fav ? "已加入收藏" : "已取消收藏");
      await loadDetail();
    } catch (err) {
      toast.error(`操作失败: ${String(err)}`);
    }
  };

  const handleUserTagsChange = async (nextTags: string[]) => {
    if (!detail) return;
    setUserTags(nextTags);
    try {
      const updated = await MetadataService.SetUserTags(detail.item.id, nextTags);
      if (updated) {
        setDetail(updated);
        setUserTags(updated.item.userTags ?? []);
      }
    } catch (err) {
      toast.error(`更新标签失败: ${String(err)}`);
    }
  };

  const adoptFromSource = async (field: string, src: RawSourceSnapshot) => {
    if (!detail) return;
    const req = emptyUpdateReq();
    switch (field) {
      case "title":
        req.title = src.title;
        break;
      case "release_date":
        req.releaseDate = src.releaseDate;
        break;
      case "runtime":
        req.runtime = src.runtime;
        break;
      case "studio":
        req.studio = src.studio;
        break;
      case "publisher":
        req.publisher = src.publisher;
        break;
      case "series":
        req.series = src.series;
        break;
      case "director":
        req.director = src.director;
        break;
      case "actors":
        req.actors = src.actors ?? [];
        break;
      case "tags":
        req.tags = src.tags ?? [];
        break;
      case "plot":
        req.plot = src.plot;
        break;
      default:
        return;
    }
    try {
      const updated = await MetadataService.UpdateFields(detail.item.id, req);
      if (updated) {
        setDetail(updated);
        syncForm(updated);
        toast.success(`已采纳 ${src.site}`);
      }
    } catch (err) {
      toast.error(`采纳失败: ${String(err)}`);
    }
  };

  const renderFieldLabel = (label: string, fieldKey: string) => {
    const src = detail?.item.fieldSources?.[fieldKey];
    const isLocked = lockedSet.has(fieldKey);
    return (
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <div className="flex items-baseline gap-2">
          <span className="text-xs text-muted-foreground">{label}</span>
          {src && <span className="font-mono text-[10px] text-accent/80">{src}</span>}
        </div>
        <button
          type="button"
          title={isLocked ? "已锁定" : "未锁定"}
          onClick={() => void toggleLock(fieldKey)}
          className="inline-flex h-5 w-5 items-center justify-center rounded text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
        >
          {isLocked ? (
            <Lock className="h-3 w-3 text-accent" />
          ) : (
            <Unlock className="h-3 w-3 opacity-50" />
          )}
        </button>
      </div>
    );
  };

  if (loading && !detail) {
    return <PageLoading label="加载档案详情..." />;
  }

  if (!detail) {
    return (
      <div className="py-28 text-center">
        <p className="font-serif text-xl">未找到档案</p>
        <button
          type="button"
          onClick={() => navigate("/")}
          className="mt-4 text-sm text-accent hover:underline cursor-pointer"
        >
          ← 返回片库
        </button>
      </div>
    );
  }

  const { item } = detail;
  const coverSrc = item.thumbLocalUrl || item.posterLocalUrl;
  const posterSrc = item.posterLocalUrl;
  const sources = detail.sources ?? [];
  const mediaFiles = detail.mediaFiles ?? [];
  const allLocalStills = Object.values(detail.extrafanartLocal ?? {}).flatMap((v) => v ?? []);
  const contentTypeLabel =
    CONTENT_TYPES.find((x) => x.key === item.contentType)?.label ?? item.contentType;
  const hasAnyMeta = Boolean(
    item.releaseDate ||
    item.runtime ||
    item.studio ||
    item.publisher ||
    item.series ||
    item.director ||
    (item.actors ?? []).length > 0 ||
    (item.tags ?? []).length > 0 ||
    item.plot,
  );

  const fileBaseName = (p: string) => p.split(/[\\/]/).pop() || p;
  const formatFileSize = (bytes: number) => {
    if (!bytes || bytes <= 0) return "";
    const gb = bytes / (1024 * 1024 * 1024);
    if (gb >= 1) return `${gb.toFixed(2)} GB`;
    return `${(bytes / (1024 * 1024)).toFixed(0)} MB`;
  };
  const handlePlayFile = async (fileId: number) => {
    try {
      await LibraryService.OpenMediaFile(fileId);
    } catch (err) {
      toast.error(`播放失败: ${String(err)}`);
    }
  };
  const handleOpenFolder = async (fileId: number) => {
    try {
      await LibraryService.OpenMediaFolder(fileId);
    } catch (err) {
      toast.error(`打开目录失败: ${String(err)}`);
    }
  };

  const compareFields = [
    { key: "title", label: "标题", current: item.title },
    { key: "release_date", label: "发行日期", current: item.releaseDate },
    { key: "runtime", label: "时长", current: item.runtime ? `${item.runtime} min` : "" },
    { key: "studio", label: "制作商", current: item.studio },
    { key: "publisher", label: "发行商", current: item.publisher },
    { key: "series", label: "系列", current: item.series },
    { key: "director", label: "导演", current: item.director },
    { key: "actors", label: "演员", current: (item.actors ?? []).join(" / ") },
    { key: "tags", label: "标签", current: (item.tags ?? []).join(", ") },
  ];

  const getSourceFieldText = (src: RawSourceSnapshot, key: string): string => {
    switch (key) {
      case "title":
        return src.title;
      case "release_date":
        return src.releaseDate;
      case "runtime":
        return src.runtime ? `${src.runtime} min` : "";
      case "studio":
        return src.studio;
      case "publisher":
        return src.publisher;
      case "series":
        return src.series;
      case "director":
        return src.director;
      case "actors":
        return (src.actors ?? []).join(" / ");
      case "tags":
        return (src.tags ?? []).join(", ");
      default:
        return "";
    }
  };

  return (
    <div>
      {/* Editorial Dossier Header */}
      <div className="border-b border-border pb-7">
        <button
          type="button"
          onClick={() => navigate("/")}
          className="mb-4 inline-flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
        >
          <ArrowLeft className="h-3.5 w-3.5" />
          片库
        </button>

        <div className="flex flex-wrap items-end justify-between gap-4 sm:gap-6">
          <div className="space-y-2">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-xs text-muted-foreground">
              <span className="font-medium text-accent">{item.number}</span>
              <span className="text-border-strong">/</span>
              <span>{contentTypeLabel}</span>
              {item.releaseDate && (
                <>
                  <span className="text-border-strong">/</span>
                  <span>{item.releaseDate}</span>
                </>
              )}
              {item.runtime > 0 && (
                <>
                  <span className="text-border-strong">/</span>
                  <span>{item.runtime} min</span>
                </>
              )}
              <span className="text-border-strong">/</span>
              <span>{mediaFiles.length} 本地</span>
            </div>
            <h1 className="font-serif text-2xl sm:text-3xl font-normal tracking-tight text-foreground">
              {item.title || item.number}
            </h1>
            {!editing && item.originalTitle && item.originalTitle !== item.title && (
              <p className="text-sm text-muted-foreground">{item.originalTitle}</p>
            )}
            {siblings.length > 1 && (
              <div className="flex flex-wrap items-center gap-2 pt-2">
                <span className="text-xs text-muted-foreground">同番号版本</span>
                {siblings.map((sib) => {
                  const active = sib.id === item.id;
                  return (
                    <button
                      key={sib.id}
                      type="button"
                      onClick={() => !active && navigate(`/metadata/${sib.id}`)}
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-[11px] transition-colors cursor-pointer",
                        active
                          ? "border-accent bg-accent/12 text-accent"
                          : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                      )}
                    >
                      <span>#{sib.id}</span>
                      <span>{sib.contentType}</span>
                      {sib.studio && <span className="font-sans">· {sib.studio}</span>}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {editing ? (
              <>
                <Button variant="outline" size="sm" onClick={handleCancelEdit} disabled={saving}>
                  取消
                </Button>
                <Button variant="ghost" size="sm" onClick={() => void setAllLocks(true)}>
                  全锁
                </Button>
                <Button variant="ghost" size="sm" onClick={() => void setAllLocks(false)}>
                  全解
                </Button>
                <Button size="sm" onClick={() => void handleSave()} disabled={saving}>
                  {saving ? "保存中..." : "保存"}
                </Button>
              </>
            ) : (
              <>
                {mediaFiles.length > 0 && (
                  <Button size="sm" onClick={() => void handlePlayFile(mediaFiles[0].id)}>
                    <Play className="h-3.5 w-3.5" />
                    播放
                  </Button>
                )}
                <Button variant="outline" size="sm" onClick={() => void handleToggleFavorite()}>
                  <Heart
                    className={cn("h-3.5 w-3.5", item.isFavorite && "fill-accent text-accent")}
                  />
                  {item.isFavorite ? "已收藏" : "收藏"}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    syncForm(detail);
                    setActiveTab("overview");
                    setEditing(true);
                  }}
                >
                  <Pencil className="h-3.5 w-3.5" />
                  编辑
                </Button>
                <div ref={moreMenuRef} className="relative">
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label="更多操作"
                    onClick={() => setMoreMenuOpen((v) => !v)}
                  >
                    <MoreHorizontal className="h-4 w-4" />
                  </Button>
                  {moreMenuOpen && (
                    <div className="absolute right-0 z-30 mt-1.5 w-36 rounded-md border border-border bg-card py-1 shadow-sm">
                      <button
                        type="button"
                        onClick={() => {
                          setMoreMenuOpen(false);
                          void handleScrape(false);
                        }}
                        className="block w-full px-3 py-1.5 text-left text-xs text-foreground transition-colors hover:bg-surface cursor-pointer"
                      >
                        刮削
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setMoreMenuOpen(false);
                          void handleScrape(true);
                        }}
                        className="block w-full px-3 py-1.5 text-left text-xs text-foreground transition-colors hover:bg-surface cursor-pointer"
                      >
                        重抓
                      </button>
                      <button
                        type="button"
                        disabled={sources.length === 0}
                        onClick={() => {
                          setMoreMenuOpen(false);
                          void handleReaggregate();
                        }}
                        className="block w-full px-3 py-1.5 text-left text-xs text-foreground transition-colors hover:bg-surface disabled:cursor-not-allowed disabled:opacity-40 cursor-pointer"
                      >
                        重聚合
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setMoreMenuOpen(false);
                          setVariantType(
                            item.contentType === "censored" ? "uncensored" : "censored",
                          );
                          setVariantStudio("");
                          setVariantOpen(true);
                        }}
                        className="block w-full px-3 py-1.5 text-left text-xs text-foreground transition-colors hover:bg-surface cursor-pointer"
                      >
                        新建同号
                      </button>
                      <div className="my-1 border-t border-border" />
                      <button
                        type="button"
                        onClick={() => {
                          setMoreMenuOpen(false);
                          setDeleteOpen(true);
                        }}
                        className="block w-full px-3 py-1.5 text-left text-xs text-destructive transition-colors hover:bg-surface cursor-pointer"
                      >
                        删除
                      </button>
                    </div>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
      </div>

      {mediaFiles.length > 0 && (
        <div className="divide-y divide-border/60 border-b border-border">
          {mediaFiles.map((mf) => {
            const tags = [
              mf.definition,
              mf.hasSub ? "字幕" : "",
              mf.mosaic,
              formatFileSize(mf.fileSize),
            ].filter(Boolean);
            return (
              <div
                key={mf.id}
                className="flex flex-wrap items-center justify-between gap-3 py-2.5 text-xs"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span className="truncate font-mono text-foreground" title={mf.path}>
                    {fileBaseName(mf.path)}
                  </span>
                  {tags.length > 0 && (
                    <span className="shrink-0 font-mono text-[11px] text-muted-foreground">
                      {tags.join(" · ")}
                    </span>
                  )}
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  <Button variant="outline" size="sm" onClick={() => void handlePlayFile(mf.id)}>
                    <Play className="h-3 w-3" />
                    播放
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => void handleOpenFolder(mf.id)}>
                    <FolderOpen className="h-3 w-3" />
                    目录
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Open 12-Column Magazine Layout */}
      <div className="mt-10 grid grid-cols-1 gap-12 lg:grid-cols-12">
        <aside className="space-y-6 lg:col-span-4">
          {coverSrc ? (
            <img
              src={coverSrc}
              alt={item.number}
              onClick={() => setLightboxSrc(coverSrc)}
              className="w-full cursor-zoom-in rounded-lg border border-border object-cover"
            />
          ) : (
            <div className="flex aspect-[3/4] w-full items-center justify-center rounded-lg border border-border bg-muted">
              <span className="font-mono text-base text-muted-foreground">{item.number}</span>
            </div>
          )}

          {posterSrc && posterSrc !== coverSrc && (
            <div className="space-y-2">
              <div className="text-[11px] uppercase tracking-wider text-muted-foreground">
                Poster
              </div>
              <img
                src={posterSrc}
                alt={`${item.number} poster`}
                onClick={() => setLightboxSrc(posterSrc)}
                className="max-h-72 cursor-zoom-in rounded-lg border border-border object-cover"
              />
            </div>
          )}

          {Object.keys(detail.scores ?? {}).length > 0 && (
            <div className="divide-y divide-border border-t border-border pt-2">
              {Object.entries(detail.scores ?? {}).map(([site, score]) => (
                <div key={site} className="flex items-baseline justify-between py-2.5">
                  <span className="font-mono text-xs uppercase text-muted-foreground">{site}</span>
                  <span className="font-serif text-xl text-foreground">
                    {score ?? 0}
                    <span className="ml-1 font-sans text-xs text-muted-foreground">/ 10</span>
                  </span>
                </div>
              ))}
            </div>
          )}
        </aside>

        <div className="lg:col-span-8">
          <Tabs value={activeTab} onValueChange={setActiveTab}>
            <TabsList>
              <TabsTrigger value="overview">{editing ? "编辑档案" : "概览"}</TabsTrigger>
              <TabsTrigger value="compare">多源 ({sources.length})</TabsTrigger>
              <TabsTrigger value="stills">剧照 ({allLocalStills.length})</TabsTrigger>
            </TabsList>

            <TabsContent value="overview" className="pt-7">
              {!editing ? (
                <div className="space-y-8">
                  {hasAnyMeta ? (
                    <>
                      <div className="grid grid-cols-2 gap-x-8 gap-y-4 border-b border-border pb-6 sm:grid-cols-3">
                        <div>
                          <div className="text-[11px] text-muted-foreground">发行日期</div>
                          <div className="mt-1 font-mono text-sm text-foreground">
                            {item.releaseDate || "—"}
                          </div>
                        </div>
                        <div>
                          <div className="text-[11px] text-muted-foreground">时长</div>
                          <div className="mt-1 font-mono text-sm text-foreground">
                            {item.runtime > 0 ? `${item.runtime} min` : "—"}
                          </div>
                        </div>
                        <div>
                          <div className="text-[11px] text-muted-foreground">制作商</div>
                          <div className="mt-1 text-sm text-foreground">{item.studio || "—"}</div>
                        </div>
                        <div>
                          <div className="text-[11px] text-muted-foreground">发行商</div>
                          <div className="mt-1 text-sm text-foreground">
                            {item.publisher || "—"}
                          </div>
                        </div>
                        <div>
                          <div className="text-[11px] text-muted-foreground">系列</div>
                          <div className="mt-1 text-sm text-foreground">{item.series || "—"}</div>
                        </div>
                        <div>
                          <div className="text-[11px] text-muted-foreground">导演</div>
                          <div className="mt-1 text-sm text-foreground">{item.director || "—"}</div>
                        </div>
                      </div>

                      {(item.actors ?? []).length > 0 && (
                        <div className="space-y-2.5">
                          <div className="text-xs text-muted-foreground">演员</div>
                          <div className="flex flex-wrap gap-2">
                            {(item.actors ?? []).map((actor) => (
                              <span
                                key={actor}
                                className="rounded-full border border-border bg-surface px-3 py-1 text-xs text-foreground"
                              >
                                {actor}
                              </span>
                            ))}
                          </div>
                        </div>
                      )}

                      {(item.tags ?? []).length > 0 && (
                        <div className="space-y-2.5">
                          <div className="text-xs text-muted-foreground">标签</div>
                          <div className="flex flex-wrap gap-1.5">
                            {(item.tags ?? []).map((tag) => (
                              <span
                                key={tag}
                                className="rounded-full border border-border px-2.5 py-0.5 text-xs text-muted-foreground"
                              >
                                {tag}
                              </span>
                            ))}
                          </div>
                        </div>
                      )}

                      {userTags.length > 0 && (
                        <div className="space-y-2.5">
                          <div className="text-xs text-muted-foreground">我的标签</div>
                          <div className="flex flex-wrap gap-1.5">
                            {userTags.map((tag) => (
                              <span
                                key={tag}
                                className="rounded-full border border-accent/40 bg-accent/10 px-2.5 py-0.5 text-xs text-accent"
                              >
                                {tag}
                              </span>
                            ))}
                          </div>
                        </div>
                      )}

                      {item.plot && (
                        <div className="space-y-2">
                          <div className="text-xs text-muted-foreground">简介</div>
                          <p className="whitespace-pre-line text-sm leading-relaxed text-foreground/90">
                            {item.plot}
                          </p>
                        </div>
                      )}
                    </>
                  ) : (
                    <div className="py-12 text-center">
                      <p className="text-sm text-muted-foreground">尚无详细元数据</p>
                      <div className="mt-4 flex items-center justify-center gap-2">
                        <Button size="sm" onClick={() => void handleScrape(false)}>
                          立即刮削
                        </Button>
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => {
                            syncForm(detail);
                            setEditing(true);
                          }}
                        >
                          手动编辑
                        </Button>
                      </div>
                    </div>
                  )}
                </div>
              ) : (
                <div className="space-y-5">
                  <div>
                    {renderFieldLabel("标题", "title")}
                    <Input
                      value={form.title}
                      onChange={(e) => setForm({ ...form, title: e.target.value })}
                    />
                  </div>
                  <div>
                    {renderFieldLabel("原标题", "original_title")}
                    <Input
                      value={form.originalTitle}
                      onChange={(e) => setForm({ ...form, originalTitle: e.target.value })}
                    />
                  </div>

                  <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
                    <div>
                      {renderFieldLabel("发行日期", "release_date")}
                      <Input
                        value={form.releaseDate}
                        onChange={(e) => setForm({ ...form, releaseDate: e.target.value })}
                        placeholder="YYYY-MM-DD"
                        className="font-mono"
                      />
                    </div>
                    <div>
                      {renderFieldLabel("时长（分钟）", "runtime")}
                      <Input
                        type="number"
                        min={0}
                        value={form.runtime}
                        onChange={(e) => setForm({ ...form, runtime: Number(e.target.value) || 0 })}
                        className="font-mono"
                      />
                    </div>
                    <div>
                      {renderFieldLabel("制作商", "studio")}
                      <Input
                        value={form.studio}
                        onChange={(e) => setForm({ ...form, studio: e.target.value })}
                      />
                    </div>
                    <div>
                      {renderFieldLabel("发行商", "publisher")}
                      <Input
                        value={form.publisher}
                        onChange={(e) => setForm({ ...form, publisher: e.target.value })}
                      />
                    </div>
                    <div>
                      {renderFieldLabel("系列", "series")}
                      <Input
                        value={form.series}
                        onChange={(e) => setForm({ ...form, series: e.target.value })}
                      />
                    </div>
                    <div>
                      {renderFieldLabel("导演", "director")}
                      <Input
                        value={form.director}
                        onChange={(e) => setForm({ ...form, director: e.target.value })}
                      />
                    </div>
                  </div>

                  <div>
                    {renderFieldLabel("演员", "actors")}
                    <TagInput
                      value={form.actors}
                      onChange={(actors) => setForm({ ...form, actors })}
                    />
                  </div>
                  <div>
                    {renderFieldLabel("标签", "tags")}
                    <TagInput value={form.tags} onChange={(tags) => setForm({ ...form, tags })} />
                  </div>
                  <div>
                    <div className="mb-1.5 text-xs text-muted-foreground">
                      我的标签（与刮削隔离）
                    </div>
                    <TagInput
                      value={userTags}
                      onChange={(next) => void handleUserTagsChange(next)}
                      placeholder="输入自定义标签后回车"
                    />
                  </div>
                  <div>
                    {renderFieldLabel("简介", "plot")}
                    <Textarea
                      rows={4}
                      value={form.plot}
                      onChange={(e) => setForm({ ...form, plot: e.target.value })}
                    />
                  </div>

                  <div className="flex items-center gap-2 pt-2">
                    <Button onClick={() => void handleSave()} disabled={saving}>
                      {saving ? "保存中..." : "保存"}
                    </Button>
                    <Button variant="outline" onClick={handleCancelEdit} disabled={saving}>
                      取消
                    </Button>
                  </div>
                </div>
              )}
            </TabsContent>

            <TabsContent value="compare" className="pt-6">
              {sources.length === 0 ? (
                <div className="py-16 text-center text-sm text-muted-foreground">暂无多源快照</div>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-24">字段</TableHead>
                      <TableHead>当前</TableHead>
                      {sources.map((src) => (
                        <TableHead key={src.site}>{src.site}</TableHead>
                      ))}
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {compareFields.map((row) => (
                      <TableRow key={row.key}>
                        <TableCell className="text-xs text-muted-foreground">{row.label}</TableCell>
                        <TableCell>
                          <div>{row.current || "—"}</div>
                          {item.fieldSources?.[row.key] && (
                            <span className="font-mono text-[10px] text-accent/80">
                              {item.fieldSources[row.key]}
                            </span>
                          )}
                        </TableCell>
                        {sources.map((src) => {
                          const text = getSourceFieldText(src, row.key);
                          return (
                            <TableCell key={src.site}>
                              <div>{text || "—"}</div>
                              {text && (
                                <button
                                  type="button"
                                  onClick={() => void adoptFromSource(row.key, src)}
                                  className="mt-1 text-[11px] text-accent hover:underline cursor-pointer"
                                >
                                  采纳
                                </button>
                              )}
                            </TableCell>
                          );
                        })}
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </TabsContent>

            <TabsContent value="stills" className="pt-6">
              {allLocalStills.length === 0 ? (
                <div className="py-16 text-center text-sm text-muted-foreground">尚无本地剧照</div>
              ) : (
                <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                  {allLocalStills.map((url) => (
                    <img
                      key={url}
                      src={url}
                      alt="still"
                      onClick={() => setLightboxSrc(url)}
                      className="h-32 w-full cursor-zoom-in rounded-lg border border-border object-cover transition-opacity hover:opacity-90"
                    />
                  ))}
                </div>
              )}
            </TabsContent>
          </Tabs>
        </div>
      </div>

      {/* Lightbox Dialog */}
      <Dialog open={lightboxSrc !== null} onOpenChange={(o) => !o && setLightboxSrc(null)}>
        <DialogContent className="max-w-4xl border-none bg-transparent p-2 shadow-none">
          {lightboxSrc && (
            <img
              src={lightboxSrc}
              alt="preview"
              className="mx-auto max-h-[84vh] rounded-lg object-contain"
            />
          )}
        </DialogContent>
      </Dialog>

      {/* Create Same-Number Variant Dialog */}
      <Dialog open={variantOpen} onOpenChange={setVariantOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>新建 {item.number} 同号条目</DialogTitle>
            <DialogDescription>用于区分不同片商或有码/无码撞号版本。</DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">内容类型</label>
              <Select value={variantType} onValueChange={setVariantType}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {CONTENT_TYPES.map((ct) => (
                    <SelectItem key={ct.key} value={ct.key}>
                      {ct.label} ({ct.key})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">片商（可选）</label>
              <Input
                value={variantStudio}
                onChange={(e) => setVariantStudio(e.target.value)}
                placeholder="例如 一本道 / パコパコママ"
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setVariantOpen(false)}>
              取消
            </Button>
            <Button onClick={() => void handleCreateVariant()} disabled={creatingVariant}>
              {creatingVariant ? "创建中..." : "创建"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <Dialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>删除 {item.number}</DialogTitle>
            <DialogDescription>仅移除数据库条目，磁盘视频文件不受影响。</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteOpen(false)}>
              取消
            </Button>
            <Button variant="destructive" onClick={() => void handleDelete()}>
              删除
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
