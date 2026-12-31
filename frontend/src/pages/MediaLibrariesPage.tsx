import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Plus, RefreshCw, Search } from "lucide-react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { LibraryUpdated, MetadataUpdated } from "../../bindings/events";
import {
  LibraryService,
  MetadataService,
  type LibraryItem,
  type MediaFileItem,
  type MetadataItem,
} from "../../bindings/magpie/internal/app";
import { Button } from "../components/ui/button";
import { Checkbox } from "../components/ui/checkbox";
import { TableSkeleton } from "../components/ui/loading";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { Input } from "../components/ui/input";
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
import { RESOURCE_OPTIONS } from "../lib/constants";

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let val = bytes;
  let i = 0;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

const FILE_STATUS_LABELS: Record<string, string> = {
  pending: "待关联",
  linked: "已关联",
  organized: "已整理",
};

const SOURCE_LABELS: Record<string, string> = {
  local: "本地",
  webdav: "WebDAV",
  smb: "SMB",
};

const MOVE_MODE_LABELS: Record<string, string> = {
  move: "移动",
  copy: "复制",
  hardlink: "硬链接",
  symlink: "软链接",
  strm: "STRM 索引",
};

const AUTOMATION_LABELS: Record<string, string> = {
  none: "关闭",
  watch: "仅监控关联",
  scrape: "自动刮削",
};

function formatLibraryLocation(lib: LibraryItem): string {
  const st = lib.sourceType || "local";
  if (st === "webdav") {
    const base = lib.endpoint.replace(/\/+$/, "");
    const sub = lib.rootPath === "/" ? "" : lib.rootPath;
    return `${base}${sub}`;
  }
  if (st === "smb") {
    const sub = lib.rootPath && lib.rootPath !== "/" ? lib.rootPath.replace(/\//g, "\\") : "";
    return `\\\\${lib.endpoint}\\${lib.shareName}${sub}`;
  }
  return lib.rootPath;
}

interface LibraryFormState {
  name: string;
  sourceType: "local" | "webdav" | "smb";
  endpoint: string;
  shareName: string;
  username: string;
  password: string;
  rootPath: string;
  outputDir: string;
  strmOutputDir: string;
  automation: string;
  autoOrganize: boolean;
  moveMode: string;
  videoTemplate: string;
  writeNfo: boolean;
  copyResources: string[];
  minFileSizeMB: number;
}

const defaultLibForm: LibraryFormState = {
  name: "",
  sourceType: "local",
  endpoint: "",
  shareName: "",
  username: "",
  password: "",
  rootPath: "",
  outputDir: "",
  strmOutputDir: "",
  automation: "scrape",
  autoOrganize: false,
  moveMode: "move",
  videoTemplate: "{actor}/{number}/{number}[-CD{cd?}][-{sub?}]",
  writeNfo: true,
  copyResources: ["poster", "thumb"],
  minFileSizeMB: 0,
};

export default function MediaLibrariesPage() {
  const navigate = useNavigate();

  const [libraries, setLibraries] = useState<LibraryItem[]>([]);
  const [files, setFiles] = useState<MediaFileItem[]>([]);
  const [loadingLibs, setLoadingLibs] = useState(true);
  const [loadingFiles, setLoadingFiles] = useState(true);
  const [rescanning, setRescanning] = useState(false);
  const [filesTotal, setFilesTotal] = useState(0);
  const [filterLibId, setFilterLibId] = useState<number>(0);
  const [filterStatus, setFilterStatus] = useState<string>("");
  const [filterKeyword, setFilterKeyword] = useState<string>("");
  const [selectedIds, setSelectedIds] = useState<number[]>([]);

  const [formOpen, setFormOpen] = useState(false);
  const [editingLib, setEditingLib] = useState<LibraryItem | null>(null);
  const [libForm, setLibForm] = useState<LibraryFormState>(defaultLibForm);
  const [submitting, setSubmitting] = useState(false);
  const [testingConn, setTestingConn] = useState(false);
  const [deleteLib, setDeleteLib] = useState<LibraryItem | null>(null);

  const [bindTarget, setBindTarget] = useState<MediaFileItem | null>(null);
  const [bindNumber, setBindNumber] = useState("");
  const [bindCandidates, setBindCandidates] = useState<MetadataItem[]>([]);
  const [bindSelectedMetaId, setBindSelectedMetaId] = useState<number>(0);
  const [bindScrapeIfMissing, setBindScrapeIfMissing] = useState(true);
  const [bindSubmitting, setBindSubmitting] = useState(false);

  const [previewModal, setPreviewModal] = useState<{
    title: string;
    src: string;
    dst: string;
  } | null>(null);

  const loadLibraries = useCallback(async () => {
    setLoadingLibs(true);
    try {
      const list = await LibraryService.List();
      setLibraries(list ?? []);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    } finally {
      setLoadingLibs(false);
    }
  }, []);

  const loadFiles = useCallback(async () => {
    setLoadingFiles(true);
    try {
      const res = await LibraryService.ListMediaFiles({
        libraryId: filterLibId,
        status: filterStatus,
        keyword: filterKeyword,
        page: 1,
        pageSize: 100,
      });
      setFiles(res.items ?? []);
      setFilesTotal(res.total);
    } catch (err) {
      toast.error(`加载失败: ${String(err)}`);
    } finally {
      setLoadingFiles(false);
    }
  }, [filterLibId, filterStatus, filterKeyword]);

  useEffect(() => {
    void loadLibraries();
  }, [loadLibraries]);

  useEffect(() => {
    void loadFiles();
  }, [loadFiles]);

  useEffect(() => {
    const offLib = Events.On(LibraryUpdated, () => {
      void loadLibraries();
      void loadFiles();
    });
    const offMeta = Events.On(MetadataUpdated, () => {
      void loadFiles();
    });
    return () => {
      offLib();
      offMeta();
    };
  }, [loadLibraries, loadFiles]);

  const openCreate = () => {
    setEditingLib(null);
    setLibForm(defaultLibForm);
    setFormOpen(true);
  };

  const openEdit = (lib: LibraryItem) => {
    setEditingLib(lib);
    const st = (
      lib.sourceType === "webdav" || lib.sourceType === "smb" ? lib.sourceType : "local"
    ) as "local" | "webdav" | "smb";
    setLibForm({
      name: lib.name,
      sourceType: st,
      endpoint: lib.endpoint || "",
      shareName: lib.shareName || "",
      username: lib.username || "",
      password: "",
      rootPath: lib.rootPath,
      outputDir: lib.outputDir || "",
      strmOutputDir: lib.strmOutputDir || "",
      automation: lib.automation,
      autoOrganize: lib.autoOrganize,
      moveMode: lib.moveMode,
      videoTemplate: lib.videoTemplate,
      writeNfo: lib.writeNfo,
      copyResources: lib.copyResources ?? ["poster", "thumb"],
      minFileSizeMB: Math.round((lib.minFileSize || 0) / (1024 * 1024)),
    });
    setFormOpen(true);
  };

  const handleTestConnection = async () => {
    setTestingConn(true);
    try {
      const msg = await LibraryService.TestLibraryConnection({
        libraryId: editingLib?.id ?? 0,
        name: libForm.name,
        sourceType: libForm.sourceType,
        endpoint: libForm.endpoint,
        shareName: libForm.shareName,
        username: libForm.username,
        password: libForm.password,
        rootPath: libForm.rootPath,
        outputDir: libForm.outputDir.trim(),
        strmOutputDir: libForm.strmOutputDir,
        automation: libForm.automation,
        autoOrganize: libForm.autoOrganize,
        moveMode: libForm.moveMode,
        videoTemplate: libForm.videoTemplate,
        writeNfo: libForm.writeNfo,
        copyResources: libForm.copyResources,
        minFileSize: 0,
      });
      toast.success(msg || "连接成功");
    } catch (err) {
      toast.error(`连接失败: ${String(err)}`);
    } finally {
      setTestingConn(false);
    }
  };

  const toggleCopyResource = (val: string) => {
    setLibForm((prev) => ({
      ...prev,
      copyResources: prev.copyResources.includes(val)
        ? prev.copyResources.filter((r) => r !== val)
        : [...prev.copyResources, val],
    }));
  };

  const handleSubmitLib = async () => {
    if (!editingLib) {
      if (libForm.sourceType === "local" && !libForm.rootPath.trim()) {
        toast.warning("请输入目录路径");
        return;
      }
      if (libForm.sourceType === "webdav" && !libForm.endpoint.trim()) {
        toast.warning("请输入 WebDAV 地址");
        return;
      }
      if (libForm.sourceType === "smb" && (!libForm.endpoint.trim() || !libForm.shareName.trim())) {
        toast.warning("请输入 SMB 服务器地址与共享名");
        return;
      }
    }
    setSubmitting(true);
    try {
      const minBytes = Math.max(0, libForm.minFileSizeMB || 0) * 1024 * 1024;
      if (editingLib) {
        await LibraryService.Update(editingLib.id, {
          name: libForm.name,
          endpoint: libForm.endpoint,
          shareName: libForm.shareName,
          username: libForm.username,
          password: libForm.password,
          rootPath: libForm.rootPath,
          outputDir: libForm.outputDir.trim(),
          strmOutputDir: libForm.strmOutputDir,
          automation: libForm.automation,
          autoOrganize: libForm.autoOrganize,
          moveMode: libForm.moveMode,
          videoTemplate: libForm.videoTemplate,
          writeNfo: libForm.writeNfo,
          copyResources: libForm.copyResources,
          minFileSize: minBytes,
        });
        toast.success("已更新");
      } else {
        await LibraryService.Create({
          libraryId: 0,
          name: libForm.name,
          sourceType: libForm.sourceType,
          endpoint: libForm.endpoint,
          shareName: libForm.shareName,
          username: libForm.username,
          password: libForm.password,
          rootPath: libForm.rootPath,
          outputDir: libForm.outputDir.trim(),
          strmOutputDir: libForm.strmOutputDir,
          automation: libForm.automation,
          autoOrganize: libForm.autoOrganize,
          moveMode: libForm.moveMode,
          videoTemplate: libForm.videoTemplate,
          writeNfo: libForm.writeNfo,
          copyResources: libForm.copyResources,
          minFileSize: minBytes,
        });
        toast.success("已添加媒体库");
      }
      setFormOpen(false);
      await loadLibraries();
    } catch (err) {
      toast.error(`保存失败: ${String(err)}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleScan = async (lib: LibraryItem) => {
    try {
      await LibraryService.ScanLibrary(lib.id);
      toast.success(`已入队扫描：${lib.name}`);
    } catch (err) {
      toast.error(`扫描失败: ${String(err)}`);
    }
  };

  const confirmDeleteLib = async () => {
    if (!deleteLib) return;
    try {
      await LibraryService.Delete(deleteLib.id);
      toast.success(`已移除 ${deleteLib.name}`);
      setDeleteLib(null);
      await loadLibraries();
      await loadFiles();
    } catch (err) {
      toast.error(`移除失败: ${String(err)}`);
    }
  };

  const lookupBindCandidates = async (num: string) => {
    const trimmed = num.trim();
    if (!trimmed) {
      setBindCandidates([]);
      setBindSelectedMetaId(0);
      return;
    }
    try {
      const safe = (await MetadataService.ListByNumber(trimmed)) ?? [];
      setBindCandidates(safe);
      setBindSelectedMetaId(safe.length === 1 ? safe[0].id : 0);
    } catch {
      setBindCandidates([]);
      setBindSelectedMetaId(0);
    }
  };

  const openBindModal = (file: MediaFileItem) => {
    setBindTarget(file);
    const initialNum = file.extractedNumber || "";
    setBindNumber(initialNum);
    setBindScrapeIfMissing(true);
    void lookupBindCandidates(initialNum);
  };

  const handleBind = async () => {
    if (!bindTarget || !bindNumber.trim()) {
      toast.warning("请输入番号");
      return;
    }
    if (bindCandidates.length > 1 && bindSelectedMetaId <= 0) {
      toast.warning("该番号存在多个条目，请先选择具体条目");
      return;
    }
    setBindSubmitting(true);
    try {
      if (bindSelectedMetaId > 0) {
        await LibraryService.BindMediaFileToMetadata(bindTarget.id, bindSelectedMetaId);
      } else {
        await LibraryService.BindMediaFile(bindTarget.id, bindNumber.trim(), bindScrapeIfMissing);
      }
      toast.success(`已指认 ${bindNumber.trim()}`);
      setBindTarget(null);
      await loadFiles();
    } catch (err) {
      toast.error(`指认失败: ${String(err)}`);
    } finally {
      setBindSubmitting(false);
    }
  };

  const handlePreviewPath = async (file: MediaFileItem) => {
    try {
      const target = await LibraryService.PreviewOrganizePath(file.id);
      setPreviewModal({
        title: file.metadataNumber || file.fileName,
        src: file.path,
        dst: target,
      });
    } catch (err) {
      toast.error(`预览失败: ${String(err)}`);
    }
  };

  const handleOpenMedia = async (file: MediaFileItem) => {
    try {
      await LibraryService.OpenMediaFile(file.id);
    } catch (err) {
      toast.error(`打开视频失败: ${String(err)}`);
    }
  };

  const handleRevealMedia = async (file: MediaFileItem) => {
    try {
      await LibraryService.OpenMediaFolder(file.id);
    } catch (err) {
      toast.error(`打开目录失败: ${String(err)}`);
    }
  };

  const handleOrganize = async (ids: number[]) => {
    if (ids.length === 0) return;
    try {
      await LibraryService.OrganizeFiles(ids);
      toast.success(`已入队整理 ${ids.length} 项`);
      setSelectedIds([]);
    } catch (err) {
      toast.error(`整理失败: ${String(err)}`);
    }
  };

  const handleRescanAll = async (targetLibId?: number) => {
    const targets =
      targetLibId && targetLibId > 0 ? libraries.filter((l) => l.id === targetLibId) : libraries;
    if (targets.length === 0) return;
    setRescanning(true);
    try {
      const results = await Promise.allSettled(
        targets.map((l) => LibraryService.ScanLibrary(l.id)),
      );
      const okCount = results.filter((r) => r.status === "fulfilled").length;
      if (okCount > 0) {
        toast.success(
          targets.length === 1
            ? `已入队重新扫描「${targets[0].name}」`
            : `已入队重新扫描 ${okCount} 个目录`,
        );
      } else {
        toast.error("重新扫描入队失败");
      }
      await Promise.all([loadLibraries(), loadFiles()]);
    } catch (err) {
      toast.error(`重新扫描失败: ${String(err)}`);
    } finally {
      setRescanning(false);
    }
  };

  const toggleSelect = (id: number) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const selectableIds = files.filter((f) => Boolean(f.metadataId)).map((f) => f.id);
  const allSelectableChecked =
    selectableIds.length > 0 && selectableIds.every((id) => selectedIds.includes(id));

  const toggleSelectAll = () => {
    if (allSelectableChecked) {
      setSelectedIds((prev) => prev.filter((id) => !selectableIds.includes(id)));
    } else {
      setSelectedIds((prev) => Array.from(new Set([...prev, ...selectableIds])));
    }
  };

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
        <div className="flex items-baseline gap-4 sm:gap-5">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            媒体库
          </h1>
          <div className="font-mono text-xs text-muted-foreground tabular-nums">
            <span>{libraries.length} 目录</span>
            <span className="mx-2 text-border-strong">/</span>
            <span>{filesTotal} 文件</span>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            onClick={() => void handleRescanAll()}
            disabled={rescanning || libraries.length === 0}
          >
            <RefreshCw className={cn("h-3.5 w-3.5", rescanning && "animate-spin")} />
            重新扫描
          </Button>
          <Button onClick={openCreate}>
            <Plus className="h-3.5 w-3.5" />
            添加目录
          </Button>
        </div>
      </div>

      <div className="mt-6">
        <Tabs defaultValue="libraries">
          <TabsList>
            <TabsTrigger value="libraries">目录 ({libraries.length})</TabsTrigger>
            <TabsTrigger value="files">文件 ({filesTotal})</TabsTrigger>
          </TabsList>

          <TabsContent value="libraries" className="pt-6">
            {loadingLibs && libraries.length === 0 ? (
              <TableSkeleton rows={4} columns={5} label="加载媒体库目录..." />
            ) : libraries.length === 0 ? (
              <div className="py-24 text-center">
                <p className="font-serif text-xl text-foreground">尚无媒体库</p>
                <button
                  type="button"
                  onClick={openCreate}
                  className="mt-3 text-sm text-accent hover:underline cursor-pointer"
                >
                  添加第一个本地目录 →
                </button>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>名称</TableHead>
                    <TableHead>路径</TableHead>
                    <TableHead>监控</TableHead>
                    <TableHead>整理</TableHead>
                    <TableHead>文件</TableHead>
                    <TableHead className="text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {libraries.map((lib) => (
                    <TableRow key={lib.id}>
                      <TableCell className="whitespace-nowrap font-medium">
                        <div className="flex items-center gap-2">
                          <span>{lib.name}</span>
                          <span className="rounded border border-border bg-secondary/70 px-1.5 py-0.5 text-[10px] text-muted-foreground">
                            {SOURCE_LABELS[lib.sourceType || "local"] ?? "本地"}
                          </span>
                        </div>
                      </TableCell>
                      <TableCell className="max-w-[320px]">
                        <div
                          className="truncate font-mono text-xs text-muted-foreground"
                          title={formatLibraryLocation(lib)}
                        >
                          {formatLibraryLocation(lib)}
                        </div>
                        {lib.outputDir && (
                          <div
                            className="truncate font-mono text-[11px] text-muted-foreground/75"
                            title={`输出目录：${lib.outputDir}`}
                          >
                            → {lib.outputDir}
                          </div>
                        )}
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-xs text-foreground">
                        {AUTOMATION_LABELS[lib.automation] ?? lib.automation}
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                        {MOVE_MODE_LABELS[lib.moveMode] ?? lib.moveMode}
                        {lib.autoOrganize ? " · 自动" : ""}
                      </TableCell>
                      <TableCell className="whitespace-nowrap font-mono text-xs tabular-nums">
                        {lib.fileCount}
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-right">
                        <div className="inline-flex items-center gap-3 text-xs">
                          <button
                            type="button"
                            onClick={() => void handleScan(lib)}
                            className="text-foreground hover:text-accent cursor-pointer"
                          >
                            重新扫描
                          </button>
                          <button
                            type="button"
                            onClick={() => openEdit(lib)}
                            className="text-muted-foreground hover:text-foreground cursor-pointer"
                          >
                            编辑
                          </button>
                          <button
                            type="button"
                            onClick={() => setDeleteLib(lib)}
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

          <TabsContent value="files" className="space-y-6 pt-6">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2.5">
                <Select
                  value={String(filterLibId)}
                  onValueChange={(value) => setFilterLibId(Number(value))}
                >
                  <SelectTrigger className="w-36">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="0">全部目录</SelectItem>
                    {libraries.map((l) => (
                      <SelectItem key={l.id} value={String(l.id)}>
                        {l.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>

                <Select value={filterStatus} onValueChange={setFilterStatus}>
                  <SelectTrigger className="w-28">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="">全部状态</SelectItem>
                    {Object.entries(FILE_STATUS_LABELS).map(([status, label]) => (
                      <SelectItem key={status} value={status}>
                        {label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>

                <div className="relative w-full sm:w-56">
                  <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
                  <Input
                    value={filterKeyword}
                    onChange={(e) => setFilterKeyword(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") void loadFiles();
                    }}
                    placeholder="筛选文件名..."
                    className="rounded-full pl-9"
                  />
                </div>
              </div>

              <div className="flex items-center gap-2">
                {selectedIds.length > 0 && (
                  <Button size="sm" onClick={() => void handleOrganize(selectedIds)}>
                    整理所选 ({selectedIds.length})
                  </Button>
                )}
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void handleRescanAll(filterLibId)}
                  disabled={rescanning || libraries.length === 0}
                >
                  <RefreshCw className={cn("h-3.5 w-3.5", rescanning && "animate-spin")} />
                  重新扫描
                </Button>
              </div>
            </div>

            {loadingFiles && files.length === 0 ? (
              <TableSkeleton rows={6} columns={6} label="加载本地视频索引..." />
            ) : files.length === 0 ? (
              <div className="py-20 text-center text-sm text-muted-foreground">
                暂无本地视频索引
              </div>
            ) : (
              <div className={loadingFiles ? "opacity-60 transition-opacity" : ""}>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-10">
                        <Checkbox
                          disabled={selectableIds.length === 0}
                          checked={allSelectableChecked}
                          onCheckedChange={toggleSelectAll}
                          aria-label="全选可整理文件"
                        />
                      </TableHead>
                      <TableHead>文件</TableHead>
                      <TableHead className="whitespace-nowrap">大小</TableHead>
                      <TableHead className="whitespace-nowrap">标记</TableHead>
                      <TableHead className="whitespace-nowrap">关联档案</TableHead>
                      <TableHead className="whitespace-nowrap">状态</TableHead>
                      <TableHead className="whitespace-nowrap text-right">操作</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {files.map((file) => {
                      const flags = [
                        file.definition ? file.definition.toUpperCase() : "",
                        file.hasSub ? "中字" : "",
                        file.mosaic === "cracked"
                          ? "破解"
                          : file.mosaic === "leaked"
                            ? "流出"
                            : file.mosaic === "uncensored"
                              ? "无码"
                              : "",
                      ].filter(Boolean);
                      const statusDotClass =
                        file.status === "organized"
                          ? "bg-emerald-700"
                          : file.status === "linked"
                            ? "bg-accent"
                            : "bg-muted-foreground/50";
                      return (
                        <TableRow key={file.id}>
                          <TableCell>
                            <Checkbox
                              disabled={!file.metadataId}
                              checked={selectedIds.includes(file.id)}
                              onCheckedChange={() => toggleSelect(file.id)}
                            />
                          </TableCell>
                          <TableCell>
                            <span
                              title={file.path}
                              className="block max-w-[280px] truncate text-sm text-foreground"
                            >
                              {file.fileName}
                            </span>
                            <span className="text-[11px] text-muted-foreground">
                              {file.libraryName}
                            </span>
                          </TableCell>
                          <TableCell className="whitespace-nowrap font-mono text-xs tabular-nums text-muted-foreground">
                            {formatBytes(file.fileSize)}
                          </TableCell>
                          <TableCell className="whitespace-nowrap">
                            {flags.length > 0 ? (
                              <div className="flex items-center gap-1">
                                {flags.map((flag) => (
                                  <span
                                    key={flag}
                                    className="rounded border border-border bg-surface px-1.5 py-0.5 text-[10px] text-muted-foreground"
                                  >
                                    {flag}
                                  </span>
                                ))}
                              </div>
                            ) : (
                              <span className="text-xs text-muted-foreground">—</span>
                            )}
                          </TableCell>
                          <TableCell className="whitespace-nowrap">
                            {file.metadataId ? (
                              <button
                                type="button"
                                onClick={() => navigate(`/metadata/${file.metadataId}`)}
                                className="font-mono text-xs font-medium text-accent hover:underline cursor-pointer"
                              >
                                {file.metadataNumber || `#${file.metadataId}`}
                              </button>
                            ) : (
                              <span className="font-mono text-xs text-muted-foreground">
                                {file.extractedNumber || "—"}
                              </span>
                            )}
                          </TableCell>
                          <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                            <span className="inline-flex items-center gap-1.5">
                              <span className={cn("h-1.5 w-1.5 rounded-full", statusDotClass)} />
                              {FILE_STATUS_LABELS[file.status] ?? FILE_STATUS_LABELS.pending}
                            </span>
                          </TableCell>
                          <TableCell className="whitespace-nowrap text-right">
                            <div className="inline-flex items-center gap-3 text-xs">
                              <button
                                type="button"
                                title={file.path}
                                onClick={() => void handleOpenMedia(file)}
                                className="text-foreground hover:text-accent cursor-pointer"
                              >
                                播放
                              </button>
                              <button
                                type="button"
                                title="打开所在目录并选中文件"
                                onClick={() => void handleRevealMedia(file)}
                                className="text-muted-foreground hover:text-foreground cursor-pointer"
                              >
                                目录
                              </button>
                              <button
                                type="button"
                                onClick={() => openBindModal(file)}
                                className="text-muted-foreground hover:text-foreground cursor-pointer"
                              >
                                指认
                              </button>
                              {file.metadataId && (
                                <>
                                  <button
                                    type="button"
                                    onClick={() => void handlePreviewPath(file)}
                                    className="text-muted-foreground hover:text-foreground cursor-pointer"
                                  >
                                    预览
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() => void handleOrganize([file.id])}
                                    className="text-foreground hover:text-accent cursor-pointer"
                                  >
                                    整理
                                  </button>
                                </>
                              )}
                            </div>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              </div>
            )}
          </TabsContent>
        </Tabs>
      </div>

      {/* Create / Edit Library Dialog */}
      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent className="max-h-[88vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>{editingLib ? editingLib.name : "添加媒体库"}</DialogTitle>
          </DialogHeader>

          <div className="space-y-4">
            {!editingLib && (
              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">来源类型</label>
                <div className="grid grid-cols-3 gap-2">
                  {(
                    [
                      { value: "local", label: "本地目录" },
                      { value: "webdav", label: "WebDAV" },
                      { value: "smb", label: "SMB" },
                    ] as const
                  ).map((opt) => {
                    const active = libForm.sourceType === opt.value;
                    return (
                      <button
                        key={opt.value}
                        type="button"
                        onClick={() =>
                          setLibForm((prev) => ({
                            ...prev,
                            sourceType: opt.value,
                            rootPath: opt.value === "local" ? "" : prev.rootPath || "/",
                            moveMode:
                              opt.value !== "local" &&
                              prev.moveMode !== "move" &&
                              prev.moveMode !== "strm"
                                ? "move"
                                : prev.moveMode,
                          }))
                        }
                        className={cn(
                          "rounded-md border px-3 py-1.5 text-xs transition-colors cursor-pointer",
                          active
                            ? "border-accent bg-accent/12 text-accent font-medium"
                            : "border-border text-muted-foreground hover:text-foreground",
                        )}
                      >
                        {opt.label}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">名称</label>
              <Input
                value={libForm.name}
                onChange={(e) => setLibForm({ ...libForm, name: e.target.value })}
                placeholder="留空默认使用目录或共享名"
              />
            </div>

            {libForm.sourceType === "local" && !editingLib && (
              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">目录路径</label>
                <div className="flex items-center gap-2">
                  <Input
                    value={libForm.rootPath}
                    onChange={(e) => setLibForm({ ...libForm, rootPath: e.target.value })}
                    placeholder="D:\Media\Downloads"
                    className="flex-1 font-mono"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      void LibraryService.PickDirectory()
                        .then((dir) => {
                          if (dir) setLibForm((prev) => ({ ...prev, rootPath: dir }));
                        })
                        .catch(() => {})
                    }
                  >
                    浏览
                  </Button>
                </div>
              </div>
            )}

            {libForm.sourceType === "webdav" && (
              <>
                <div>
                  <label className="mb-1.5 block text-xs text-muted-foreground">WebDAV 地址</label>
                  <Input
                    value={libForm.endpoint}
                    onChange={(e) => setLibForm({ ...libForm, endpoint: e.target.value })}
                    placeholder="https://nas.local:5244/dav"
                    className="font-mono text-xs"
                  />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs text-muted-foreground">远程子目录</label>
                  <Input
                    value={libForm.rootPath}
                    onChange={(e) => setLibForm({ ...libForm, rootPath: e.target.value })}
                    placeholder="/"
                    className="font-mono text-xs"
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="mb-1.5 block text-xs text-muted-foreground">用户名</label>
                    <Input
                      value={libForm.username}
                      onChange={(e) => setLibForm({ ...libForm, username: e.target.value })}
                      placeholder="可选"
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-xs text-muted-foreground">密码</label>
                    <Input
                      type="password"
                      value={libForm.password}
                      onChange={(e) => setLibForm({ ...libForm, password: e.target.value })}
                      placeholder={editingLib?.hasPassword ? "已保存，留空不变" : "可选"}
                    />
                  </div>
                </div>
              </>
            )}

            {libForm.sourceType === "smb" && (
              <>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="mb-1.5 block text-xs text-muted-foreground">SMB 服务器</label>
                    <Input
                      value={libForm.endpoint}
                      onChange={(e) => setLibForm({ ...libForm, endpoint: e.target.value })}
                      placeholder="192.168.1.10"
                      className="font-mono text-xs"
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-xs text-muted-foreground">共享名</label>
                    <Input
                      value={libForm.shareName}
                      onChange={(e) => setLibForm({ ...libForm, shareName: e.target.value })}
                      placeholder="media"
                      className="font-mono text-xs"
                    />
                  </div>
                </div>
                <div>
                  <label className="mb-1.5 block text-xs text-muted-foreground">远程子目录</label>
                  <Input
                    value={libForm.rootPath}
                    onChange={(e) => setLibForm({ ...libForm, rootPath: e.target.value })}
                    placeholder="/"
                    className="font-mono text-xs"
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="mb-1.5 block text-xs text-muted-foreground">用户名</label>
                    <Input
                      value={libForm.username}
                      onChange={(e) => setLibForm({ ...libForm, username: e.target.value })}
                      placeholder="admin"
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-xs text-muted-foreground">密码</label>
                    <Input
                      type="password"
                      value={libForm.password}
                      onChange={(e) => setLibForm({ ...libForm, password: e.target.value })}
                      placeholder={editingLib?.hasPassword ? "已保存，留空不变" : "可选"}
                    />
                  </div>
                </div>
              </>
            )}

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">
                  {libForm.sourceType === "local" ? "监控级别" : "扫描策略"}
                </label>
                <Select
                  value={libForm.automation}
                  onValueChange={(value) => setLibForm({ ...libForm, automation: value })}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">关闭</SelectItem>
                    <SelectItem value="watch">
                      {libForm.sourceType === "local" ? "仅监控关联" : "仅扫描关联"}
                    </SelectItem>
                    <SelectItem value="scrape">
                      {libForm.sourceType === "local" ? "监控并刮削" : "扫描并刮削"}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">整理方式</label>
                <Select
                  value={libForm.moveMode}
                  onValueChange={(value) => setLibForm({ ...libForm, moveMode: value })}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="move">
                      {libForm.sourceType === "local" ? "移动（直接归档原文件）" : "远程移动"}
                    </SelectItem>
                    {libForm.sourceType === "local" && (
                      <>
                        <SelectItem value="copy">复制（保留原文件）</SelectItem>
                        <SelectItem value="hardlink">硬链接（不占双倍空间，适合做种）</SelectItem>
                        <SelectItem value="symlink">软链接（符号链接）</SelectItem>
                      </>
                    )}
                    <SelectItem value="strm">
                      {libForm.sourceType === "local" ? "STRM 索引" : "本地生成 STRM"}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            {libForm.sourceType === "local" && (
              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">
                  整理输出目录（留空则在当前媒体库目录内整理）
                </label>
                <div className="flex items-center gap-2">
                  <Input
                    value={libForm.outputDir}
                    onChange={(e) => setLibForm({ ...libForm, outputDir: e.target.value })}
                    placeholder="D:\Emby\Library（可选）"
                    className="flex-1 font-mono text-xs"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      void LibraryService.PickDirectory()
                        .then((dir) => {
                          if (dir) setLibForm((prev) => ({ ...prev, outputDir: dir }));
                        })
                        .catch(() => {})
                    }
                  >
                    浏览
                  </Button>
                </div>
              </div>
            )}

            {libForm.sourceType !== "local" && libForm.moveMode === "strm" && (
              <div>
                <label className="mb-1.5 block text-xs text-muted-foreground">
                  本地 STRM 输出目录
                </label>
                <div className="flex items-center gap-2">
                  <Input
                    value={libForm.strmOutputDir}
                    onChange={(e) => setLibForm({ ...libForm, strmOutputDir: e.target.value })}
                    placeholder="D:\Emby\Strm"
                    className="flex-1 font-mono text-xs"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      void LibraryService.PickDirectory()
                        .then((dir) => {
                          if (dir) setLibForm((prev) => ({ ...prev, strmOutputDir: dir }));
                        })
                        .catch(() => {})
                    }
                  >
                    浏览
                  </Button>
                </div>
              </div>
            )}

            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">路径模板</label>
              <Input
                value={libForm.videoTemplate}
                onChange={(e) => setLibForm({ ...libForm, videoTemplate: e.target.value })}
                className="font-mono text-xs"
              />
              <div className="mt-2 flex flex-wrap gap-1.5">
                {[
                  { label: "按演员+番号", tpl: "{actor}/{number}/{number}[-CD{cd?}][-{sub?}]" },
                  { label: "按番号", tpl: "{number}/{number}[-CD{cd?}][-{sub?}]" },
                  { label: "按年份+番号", tpl: "{year}/{number}/{number}[-CD{cd?}][-{sub?}]" },
                ].map((preset) => (
                  <button
                    key={preset.label}
                    type="button"
                    onClick={() => setLibForm({ ...libForm, videoTemplate: preset.tpl })}
                    className={cn(
                      "rounded-full border px-2.5 py-0.5 text-[11px] transition-colors cursor-pointer",
                      libForm.videoTemplate === preset.tpl
                        ? "border-accent bg-accent/12 text-accent"
                        : "border-border text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {preset.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="flex flex-wrap gap-2">
              {RESOURCE_OPTIONS.map((opt) => {
                const active = libForm.copyResources.includes(opt.value);
                return (
                  <button
                    key={opt.value}
                    type="button"
                    onClick={() => toggleCopyResource(opt.value)}
                    className={cn(
                      "rounded-full border px-3 py-1 text-xs transition-colors cursor-pointer",
                      active
                        ? "border-accent bg-accent/12 text-accent"
                        : "border-border text-muted-foreground",
                    )}
                  >
                    {opt.label}
                  </button>
                );
              })}
            </div>

            <div>
              <label className="mb-1.5 block text-xs text-muted-foreground">最小体积（MB）</label>
              <Input
                type="number"
                min={0}
                value={libForm.minFileSizeMB}
                onChange={(e) =>
                  setLibForm({ ...libForm, minFileSizeMB: Number(e.target.value) || 0 })
                }
                className="w-36 font-mono"
              />
            </div>

            <div className="flex items-center gap-8 pt-1">
              <label className="flex items-center gap-2.5 text-sm cursor-pointer">
                <Switch
                  checked={libForm.autoOrganize}
                  onCheckedChange={(v) => setLibForm({ ...libForm, autoOrganize: v })}
                />
                <span>自动整理</span>
              </label>
              <label className="flex items-center gap-2.5 text-sm cursor-pointer">
                <Switch
                  checked={libForm.writeNfo}
                  onCheckedChange={(v) => setLibForm({ ...libForm, writeNfo: v })}
                />
                <span>写出 NFO</span>
              </label>
            </div>
          </div>

          <DialogFooter className="sm:justify-between">
            <Button
              type="button"
              variant="outline"
              onClick={() => void handleTestConnection()}
              disabled={testingConn}
            >
              {testingConn ? "测试中..." : "测试连接"}
            </Button>
            <div className="flex items-center gap-2">
              <Button variant="outline" onClick={() => setFormOpen(false)}>
                取消
              </Button>
              <Button onClick={() => void handleSubmitLib()} disabled={submitting}>
                保存
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Library Confirm */}
      <Dialog open={deleteLib !== null} onOpenChange={(o) => !o && setDeleteLib(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>移除「{deleteLib?.name}」</DialogTitle>
            <DialogDescription>仅清除数据库索引，不删除磁盘文件。</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteLib(null)}>
              取消
            </Button>
            <Button variant="destructive" onClick={() => void confirmDeleteLib()}>
              移除
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Bind Number Dialog */}
      <Dialog open={bindTarget !== null} onOpenChange={(o) => !o && setBindTarget(null)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>指认番号</DialogTitle>
            <DialogDescription className="truncate font-mono text-xs">
              {bindTarget?.fileName}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <Input
              value={bindNumber}
              onChange={(e) => {
                setBindNumber(e.target.value);
                void lookupBindCandidates(e.target.value);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter") void handleBind();
              }}
              placeholder="SSIS-001"
              className="font-mono"
              autoFocus
            />
            {bindCandidates.length > 1 && (
              <div className="space-y-1.5">
                <div className="text-xs text-muted-foreground">
                  同番号存在 {bindCandidates.length} 个条目，请选择目标：
                </div>
                <div className="space-y-1.5">
                  {bindCandidates.map((cand) => {
                    const active = bindSelectedMetaId === cand.id;
                    return (
                      <button
                        key={cand.id}
                        type="button"
                        onClick={() => setBindSelectedMetaId(cand.id)}
                        className={cn(
                          "flex w-full items-center justify-between rounded-lg border px-3 py-2 text-left text-xs transition-colors cursor-pointer",
                          active
                            ? "border-accent bg-accent/10 text-foreground"
                            : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                        )}
                      >
                        <span className="truncate">
                          <span className="font-mono text-accent">#{cand.id}</span> ·{" "}
                          {cand.contentType}
                          {cand.studio ? ` · ${cand.studio}` : ""} · {cand.title || cand.number}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>
            )}
            <label className="flex items-center gap-2.5 text-sm cursor-pointer">
              <Checkbox
                checked={bindScrapeIfMissing}
                onCheckedChange={(v) => setBindScrapeIfMissing(v === true)}
              />
              <span>库中不存在时立即刮削</span>
            </label>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setBindTarget(null)}>
              取消
            </Button>
            <Button onClick={() => void handleBind()} disabled={bindSubmitting}>
              确认
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Organize Path Preview Dialog */}
      <Dialog open={previewModal !== null} onOpenChange={(o) => !o && setPreviewModal(null)}>
        <DialogContent className="max-w-xl">
          <DialogHeader>
            <DialogTitle>{previewModal?.title}</DialogTitle>
          </DialogHeader>
          <div className="space-y-3 text-xs">
            <div>
              <div className="mb-1 text-muted-foreground">源路径</div>
              <div className="break-all rounded-lg border border-border bg-muted/50 p-3 font-mono">
                {previewModal?.src}
              </div>
            </div>
            <div>
              <div className="mb-1 text-muted-foreground">目标路径</div>
              <div className="break-all rounded-lg border border-accent/40 bg-accent/5 p-3 font-mono">
                {previewModal?.dst}
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button onClick={() => setPreviewModal(null)}>关闭</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
