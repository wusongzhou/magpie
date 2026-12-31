import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { motion } from "motion/react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { UpdateProgress as UpdateProgressEvent } from "../../bindings/events";
import {
  AcpService,
  LibraryService,
  ScrapeService,
  SettingsService,
  SystemService,
  type ACPPreset,
  type AppInfo,
  type SiteCheckResult,
  type SiteInfo,
  type UpdateProgress,
} from "../../bindings/magpie/internal/app";
import type { Config } from "../../bindings/magpie/internal/core/config";
import type { CheckResult } from "../../bindings/magpie/internal/core/updater";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import { Switch } from "../components/ui/switch";
import { AcpSection } from "../components/settings/AcpSection";
import { ConnectivitySection } from "../components/settings/ConnectivitySection";
import {
  CONTENT_TYPES,
  RESOURCE_OPTIONS,
  toStringArrayRecord,
  toStringRecord,
} from "../lib/constants";
import { cn } from "../lib/utils";
import { PILL_SPRING } from "../lib/motion";

interface SettingsPageProps {
  appInfo: AppInfo | null;
}

interface AndroidWailsBridge {
  platform?: () => string;
  installApk?: (apkPath: string) => string;
  openUrl?: (url: string) => void;
}

function getAndroidBridge(): AndroidWailsBridge | null {
  const w = (window as unknown as { wails?: AndroidWailsBridge }).wails;
  if (w && typeof w.platform === "function" && w.platform() === "android") {
    return w;
  }
  return null;
}

function formatBytesMB(bytes: number): string {
  if (!bytes || bytes <= 0) return "0.0 MB";
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

interface SettingsState {
  closeToTray: boolean;
  externalPlayer: string;
  proxyUrl: string;
  userAgent: string;
  timeoutSeconds: number;
  siteOrder: string[];
  contentRoutes: Record<string, string[]>;
  titlePriority: string[];
  posterPriority: string[];
  actorsPriority: string[];
  tagsPriority: string[];
  siteCookies: Record<string, string>;
  siteTokens: Record<string, string>;
  siteMirrors: Record<string, string>;
  downloadResources: string[];
  watermarkEnabled: boolean;
  watermarkPosition: string;
  watermarkScale: number;
  msType: string;
  msUrl: string;
  msApiKey: string;
  msNotifyOnOrganize: boolean;
  acpPreset: string;
  acpCommand: string;
  acpArgs: string;
  acpModel: string;
  acpEnv: string;
}

const DEFAULT_SETTINGS: SettingsState = {
  closeToTray: true,
  externalPlayer: "",
  proxyUrl: "",
  userAgent: "",
  timeoutSeconds: 30,
  siteOrder: ["dmm", "javdb", "javbus", "jav321"],
  contentRoutes: {},
  titlePriority: [],
  posterPriority: [],
  actorsPriority: [],
  tagsPriority: [],
  siteCookies: {},
  siteTokens: {},
  siteMirrors: {},
  downloadResources: ["poster", "thumb"],
  watermarkEnabled: false,
  watermarkPosition: "top-left",
  watermarkScale: 0.08,
  msType: "",
  msUrl: "",
  msApiKey: "",
  msNotifyOnOrganize: false,
  acpPreset: "codebuddy",
  acpCommand: "codebuddy",
  acpArgs: "--acp",
  acpModel: "",
  acpEnv: "",
};

export default function SettingsPage({ appInfo }: SettingsPageProps) {
  const navigate = useNavigate();
  const [saving, setSaving] = useState(false);
  const [testingMS, setTestingMS] = useState(false);
  const [testingSite, setTestingSite] = useState(false);
  const [testingBatch, setTestingBatch] = useState(false);
  const [browserSyncSite, setBrowserSyncSite] = useState<string | null>(null);
  const [openingBrowser, setOpeningBrowser] = useState(false);
  const [syncingBrowser, setSyncingBrowser] = useState(false);
  const [siteCheckResult, setSiteCheckResult] = useState<SiteCheckResult | null>(null);
  const [batchResults, setBatchResults] = useState<SiteCheckResult[]>([]);
  const [cleaning, setCleaning] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [updateResult, setUpdateResult] = useState<CheckResult | null>(null);
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [downloadingUpdate, setDownloadingUpdate] = useState(false);
  const [downloadProgress, setDownloadProgress] = useState<UpdateProgress | null>(null);
  const [downloadedApkPath, setDownloadedApkPath] = useState<string | null>(null);
  const [sites, setSites] = useState<SiteInfo[]>([]);
  const [acpPresets, setAcpPresets] = useState<ACPPreset[]>([]);
  const [activeRouteType, setActiveRouteType] = useState<string>("censored");
  const [credSite, setCredSite] = useState<string>("javdb");
  const [state, setState] = useState<SettingsState>(DEFAULT_SETTINGS);

  useEffect(() => {
    void (async () => {
      try {
        const [cfg, siteList, presetList] = await Promise.all([
          SettingsService.GetConfig(),
          ScrapeService.ListSites(),
          AcpService.ListPresets(),
        ]);
        setSites(siteList ?? []);
        setAcpPresets(presetList ?? []);
        const fp = cfg.scraping.fieldPriority ?? {};
        setState({
          closeToTray: cfg.app.closeToTray,
          externalPlayer: cfg.app.externalPlayer ?? "",
          proxyUrl: cfg.network.proxyUrl,
          userAgent: cfg.network.userAgent ?? "",
          timeoutSeconds: cfg.network.timeoutSeconds,
          siteOrder: cfg.scraping.siteOrder ?? DEFAULT_SETTINGS.siteOrder,
          contentRoutes: toStringArrayRecord(cfg.scraping.contentRoutes),
          titlePriority: fp["title"] ?? [],
          posterPriority: fp["poster"] ?? [],
          actorsPriority: fp["actors"] ?? [],
          tagsPriority: fp["tags"] ?? [],
          siteCookies: toStringRecord(cfg.scraping.siteCookies),
          siteTokens: toStringRecord(cfg.scraping.siteTokens),
          siteMirrors: toStringRecord(cfg.scraping.siteMirrors),
          downloadResources: cfg.scraping.downloadResources ?? [],
          watermarkEnabled: cfg.watermark?.enabled ?? false,
          watermarkPosition: cfg.watermark?.position ?? DEFAULT_SETTINGS.watermarkPosition,
          watermarkScale: cfg.watermark?.scale ?? DEFAULT_SETTINGS.watermarkScale,
          msType: cfg.mediaServer?.type ?? "",
          msUrl: cfg.mediaServer?.url ?? "",
          msApiKey: cfg.mediaServer?.apiKey ?? "",
          msNotifyOnOrganize: cfg.mediaServer?.notifyOnOrganize ?? false,
          acpPreset: cfg.acp?.preset ?? DEFAULT_SETTINGS.acpPreset,
          acpCommand: cfg.acp?.command ?? DEFAULT_SETTINGS.acpCommand,
          acpArgs: (cfg.acp?.args ?? []).join(" "),
          acpModel: cfg.acp?.model ?? DEFAULT_SETTINGS.acpModel,
          acpEnv: Object.entries(toStringRecord(cfg.acp?.env))
            .map(([k, v]) => `${k}=${v}`)
            .join("\n"),
        });
      } catch (err) {
        toast.error(`加载失败: ${String(err)}`);
      }
    })();
  }, []);

  const toggleOrderedItem = (
    key:
      | "siteOrder"
      | "titlePriority"
      | "posterPriority"
      | "actorsPriority"
      | "tagsPriority"
      | "downloadResources",
    val: string,
  ) => {
    setState((prev) => {
      const list = prev[key];
      return {
        ...prev,
        [key]: list.includes(val) ? list.filter((x) => x !== val) : [...list, val],
      };
    });
  };

  const toggleRouteSite = (ct: string, siteName: string) => {
    setState((prev) => {
      const current = prev.contentRoutes[ct] ?? [];
      const next = current.includes(siteName)
        ? current.filter((x) => x !== siteName)
        : [...current, siteName];
      return {
        ...prev,
        contentRoutes: { ...prev.contentRoutes, [ct]: next },
      };
    });
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const fieldPriority: Record<string, string[]> = {};
      if (state.titlePriority.length) fieldPriority["title"] = state.titlePriority;
      if (state.posterPriority.length) fieldPriority["poster"] = state.posterPriority;
      if (state.actorsPriority.length) fieldPriority["actors"] = state.actorsPriority;
      if (state.tagsPriority.length) fieldPriority["tags"] = state.tagsPriority;

      const cleanMap = (m: Record<string, string>) => {
        const out: Record<string, string> = {};
        for (const [k, v] of Object.entries(m)) {
          if (v.trim()) out[k] = v.trim();
        }
        return out;
      };

      const nextCfg: Config = {
        app: {
          theme: "light",
          closeToTray: state.closeToTray,
          externalPlayer: state.externalPlayer.trim(),
        },
        network: {
          proxyUrl: state.proxyUrl.trim(),
          userAgent: state.userAgent.trim(),
          timeoutSeconds: state.timeoutSeconds || DEFAULT_SETTINGS.timeoutSeconds,
        },
        scraping: {
          siteOrder: state.siteOrder,
          contentRoutes: state.contentRoutes,
          fieldPriority,
          siteCookies: cleanMap(state.siteCookies),
          siteTokens: cleanMap(state.siteTokens),
          siteMirrors: cleanMap(state.siteMirrors),
          downloadResources: state.downloadResources,
        },
        watermark: {
          enabled: state.watermarkEnabled,
          position: state.watermarkPosition || DEFAULT_SETTINGS.watermarkPosition,
          scale: state.watermarkScale || DEFAULT_SETTINGS.watermarkScale,
        },
        mediaServer: {
          type: state.msType,
          url: state.msUrl.trim(),
          apiKey: state.msApiKey.trim(),
          notifyOnOrganize: state.msNotifyOnOrganize,
        },
        acp: {
          preset: state.acpPreset || DEFAULT_SETTINGS.acpPreset,
          command: state.acpCommand.trim(),
          args: state.acpArgs.trim().split(/\s+/).filter(Boolean),
          model: state.acpModel.trim(),
          env: Object.fromEntries(
            state.acpEnv
              .split("\n")
              .map((line) => line.trim())
              .filter((line) => line.includes("="))
              .map((line) => {
                const idx = line.indexOf("=");
                return [line.slice(0, idx).trim(), line.slice(idx + 1).trim()];
              })
              .filter(([k]) => Boolean(k)),
          ),
        },
      };
      await SettingsService.UpdateConfig(nextCfg);
      toast.success("已保存");
    } catch (err) {
      toast.error(`保存失败: ${String(err)}`);
    } finally {
      setSaving(false);
    }
  };

  useEffect(() => {
    const off = Events.On(UpdateProgressEvent, (ev) => {
      const payload = ev.data as UpdateProgress | undefined;
      if (payload) setDownloadProgress(payload);
    });
    return () => {
      off();
    };
  }, []);

  const openExternalUrl = (url: string) => {
    const android = getAndroidBridge();
    if (android?.openUrl) {
      android.openUrl(url);
      return;
    }
    void SystemService.OpenExternalURL(url).catch((err) => toast.error(String(err)));
  };

  const triggerAndroidApkInstall = (filePath: string) => {
    const android = getAndroidBridge();
    if (!android?.installApk) {
      toast.info(`安装包已下载：${filePath}`);
      return;
    }
    const result = android.installApk(filePath);
    if (result === "ok") {
      toast.success("已调起系统安装器，请按提示完成更新");
    } else if (result === "permission_required") {
      toast.info("请先允许 Magpie「安装未知应用」，授权返回后点击「立即安装」");
    } else if (result.startsWith("error:")) {
      toast.error(result.slice("error:".length));
    } else {
      toast.error(`调起安装器失败: ${result}`);
    }
  };

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    setUpdateError(null);
    setDownloadedApkPath(null);
    try {
      const res = await SystemService.CheckForUpdate();
      setUpdateResult(res);
      if (res?.hasUpdate) {
        toast.success(`发现新版本 ${res.latestVersion}`);
      } else {
        toast.success(`当前已是最新版本 (${res?.currentVersion || appInfo?.version || ""})`);
      }
    } catch (err) {
      const msg = String(err).replace(/^RuntimeError:\s*/i, "");
      setUpdateError(msg);
      toast.error(msg);
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleInstallUpdate = async () => {
    if (!updateResult?.downloadUrl) return;
    setDownloadingUpdate(true);
    setDownloadProgress({ downloaded: 0, total: updateResult.size || 0, percent: 0 });
    try {
      const filePath = await SystemService.DownloadAndInstallUpdate({
        downloadUrl: updateResult.downloadUrl,
        assetName: updateResult.assetName,
        sha256: updateResult.sha256,
      });
      const lowerName = updateResult.assetName.toLowerCase();
      if (lowerName.endsWith(".msi")) {
        toast.success("已启动自动升级，应用即将退出并在完成后自动重启");
      } else if (lowerName.endsWith(".apk")) {
        setDownloadedApkPath(filePath);
        triggerAndroidApkInstall(filePath);
      } else {
        toast.success(`更新包已下载：${filePath}`);
      }
    } catch (err) {
      toast.error(String(err).replace(/^RuntimeError:\s*/i, ""));
    } finally {
      setDownloadingUpdate(false);
    }
  };

  const handleTestMediaServer = async () => {
    setTestingMS(true);
    try {
      const info = await SystemService.TestMediaServer({
        type: state.msType,
        url: state.msUrl.trim(),
        apiKey: state.msApiKey.trim(),
        notifyOnOrganize: state.msNotifyOnOrganize,
      });
      toast.success(`连接成功：${info}`);
    } catch (err) {
      toast.error(String(err));
    } finally {
      setTestingMS(false);
    }
  };

  const buildCheckOverrides = (siteList: string[]) => ({
    sites: siteList,
    useOverrides: true,
    proxyUrl: state.proxyUrl.trim(),
    userAgent: state.userAgent.trim(),
    siteMirrors: state.siteMirrors,
    siteCookies: state.siteCookies,
    siteTokens: state.siteTokens,
  });

  const handleTestSite = async (targetSite?: string) => {
    const name = targetSite ?? credSite;
    setTestingSite(true);
    if (!targetSite) setSiteCheckResult(null);
    try {
      const list = (await ScrapeService.TestSites(buildCheckOverrides([name]))) ?? [];
      const res = list[0];
      if (!res) return;
      if (!targetSite || targetSite === credSite) {
        setSiteCheckResult(res);
      }
      setBatchResults((prev) => {
        const idx = prev.findIndex((x) => x.site === res.site);
        if (idx >= 0) {
          const next = [...prev];
          next[idx] = res;
          return next;
        }
        return prev;
      });
      if (res.ok) {
        toast.success(`${res.displayName}：${res.message}`);
      } else {
        toast.error(`${res.displayName}：${res.message}`);
      }
    } catch (err) {
      toast.error(String(err));
    } finally {
      setTestingSite(false);
    }
  };

  const handleTestBatch = async (siteList: string[]) => {
    setTestingBatch(true);
    try {
      const list = (await ScrapeService.TestSites(buildCheckOverrides(siteList))) ?? [];
      setBatchResults(list);
      const okCount = list.filter((r) => r.ok).length;
      toast.success(`连通性测试完成：${okCount} / ${list.length} 可达`);
    } catch (err) {
      toast.error(`测试失败: ${String(err)}`);
    } finally {
      setTestingBatch(false);
    }
  };

  const handleOpenSiteBrowser = async () => {
    setOpeningBrowser(true);
    try {
      const info = await ScrapeService.OpenSiteBrowser(
        credSite,
        state.proxyUrl.trim(),
        (state.siteMirrors[credSite] ?? "").trim(),
      );
      setBrowserSyncSite(info?.site ?? credSite);
      toast.success("已打开浏览器窗口，完成访问或验证后点击「同步并关闭」");
    } catch (err) {
      toast.error(`打开浏览器失败: ${String(err)}`);
    } finally {
      setOpeningBrowser(false);
    }
  };

  const handleSyncSiteBrowser = async () => {
    setSyncingBrowser(true);
    try {
      const res = await ScrapeService.SyncSiteBrowser();
      setBrowserSyncSite(null);
      if (!res) return;
      const nextUA = res.userAgent || state.userAgent.trim();
      const nextCookies = {
        ...state.siteCookies,
        [res.site]: res.cookie,
      };
      setState((prev) => ({
        ...prev,
        userAgent: res.userAgent || prev.userAgent,
        siteCookies: { ...prev.siteCookies, [res.site]: res.cookie },
      }));
      toast.success(`已同步 ${res.cookieCount} 个 Cookie 和 User-Agent（请记得保存设置）`);
      const list =
        (await ScrapeService.TestSites({
          sites: [res.site],
          useOverrides: true,
          proxyUrl: state.proxyUrl.trim(),
          userAgent: nextUA,
          siteMirrors: state.siteMirrors,
          siteCookies: nextCookies,
          siteTokens: state.siteTokens,
        })) ?? [];
      const check = list[0];
      if (check) {
        if (check.site === credSite) {
          setSiteCheckResult(check);
        }
        setBatchResults((prev) => {
          const idx = prev.findIndex((x) => x.site === check.site);
          if (idx >= 0) {
            const next = [...prev];
            next[idx] = check;
            return next;
          }
          return prev;
        });
      }
    } catch (err) {
      setBrowserSyncSite(null);
      toast.error(`同步失败: ${String(err)}`);
    } finally {
      setSyncingBrowser(false);
    }
  };

  const handleCloseSiteBrowser = async () => {
    try {
      await ScrapeService.CloseSiteBrowser();
    } catch {
      // ignore close errors
    } finally {
      setBrowserSyncSite(null);
    }
  };

  const handleCleanup = async () => {
    setCleaning(true);
    try {
      const res = await SystemService.CleanupUnusedResources();
      const mb = ((res?.reclaimedBytes ?? 0) / (1024 * 1024)).toFixed(2);
      toast.success(`已清理 ${res?.removedCount ?? 0} 个未引用资源，释放 ${mb} MB`);
    } catch (err) {
      toast.error(`清理失败: ${String(err)}`);
    } finally {
      setCleaning(false);
    }
  };

  const renderSiteRow = (
    label: string,
    key: "siteOrder" | "titlePriority" | "posterPriority" | "actorsPriority" | "tagsPriority",
  ) => {
    const selected = state[key];
    const routeSet = new Set([...(state.contentRoutes[activeRouteType] ?? []), ...selected]);
    const visibleSites = sites.filter((s) => routeSet.size === 0 || routeSet.has(s.name));
    return (
      <div className="flex flex-wrap items-center justify-between gap-3 py-2.5">
        <span className="text-sm text-foreground">{label}</span>
        <div className="flex flex-wrap gap-1.5">
          {visibleSites.map((s) => {
            const idx = selected.indexOf(s.name);
            const active = idx >= 0;
            return (
              <button
                key={s.name}
                type="button"
                onClick={() => toggleOrderedItem(key, s.name)}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors cursor-pointer",
                  active
                    ? "border-accent bg-accent/12 text-accent"
                    : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                )}
              >
                {active && <span className="font-mono text-[10px] font-semibold">{idx + 1}</span>}
                <span>{s.displayName}</span>
              </button>
            );
          })}
        </div>
      </div>
    );
  };

  return (
    <div>
      {/* Header */}
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
        <div className="flex items-baseline gap-4 sm:gap-6">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            设置
          </h1>
          <div className="inline-flex items-center rounded-full border border-border bg-surface p-0.5 text-xs">
            <span className="rounded-full bg-card px-3 py-1 font-medium text-foreground shadow-2xs">
              偏好设置
            </span>
            <button
              type="button"
              onClick={() => navigate("/logs")}
              className="rounded-full px-3 py-1 text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
            >
              运行日志
            </button>
          </div>
        </div>
        <Button onClick={() => void handleSave()} disabled={saving}>
          {saving ? "保存中..." : "保存"}
        </Button>
      </div>

      {/* Swiss 12-Column Hairline Sections */}
      <div className="divide-y divide-border">
        {/* 1. General & Network */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12 md:py-16 lg:py-24">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">常规与网络</h2>
          </div>
          <div className="space-y-6 md:col-span-8">
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
              <div className="sm:col-span-2">
                <label className="mb-2 block text-xs text-muted-foreground">代理地址</label>
                <Input
                  value={state.proxyUrl}
                  onChange={(e) => setState({ ...state, proxyUrl: e.target.value })}
                  placeholder="http://127.0.0.1:7890"
                  className="font-mono"
                />
              </div>
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">请求超时（秒）</label>
                <Input
                  type="number"
                  min={5}
                  max={300}
                  value={state.timeoutSeconds}
                  onChange={(e) =>
                    setState({
                      ...state,
                      timeoutSeconds: Number(e.target.value) || DEFAULT_SETTINGS.timeoutSeconds,
                    })
                  }
                  className="font-mono"
                />
              </div>
            </div>

            <div>
              <label className="mb-2 block text-xs text-muted-foreground">
                User-Agent（可选，配合站点 Cookie 使用）
              </label>
              <Input
                value={state.userAgent}
                onChange={(e) => setState({ ...state, userAgent: e.target.value })}
                placeholder="留空则使用默认 Chrome UA"
                className="font-mono"
              />
            </div>

            <div>
              <label className="mb-2 block text-xs text-muted-foreground">
                外部播放器（留空时 WebDAV 自动检测 PotPlayer / mpv / VLC）
              </label>
              <div className="flex items-center gap-2">
                <Input
                  value={state.externalPlayer}
                  onChange={(e) => setState({ ...state, externalPlayer: e.target.value })}
                  placeholder="例如：C:\Program Files\DAUM\PotPlayer\PotPlayerMini64.exe"
                  className="flex-1 font-mono text-xs"
                />
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    void LibraryService.PickExternalPlayer()
                      .then((p) => {
                        if (p) setState((prev) => ({ ...prev, externalPlayer: p }));
                      })
                      .catch(() => {})
                  }
                >
                  浏览
                </Button>
              </div>
            </div>

            <div className="flex items-center justify-between pt-1">
              <span className="text-sm text-foreground">关闭窗口时最小化到托盘</span>
              <Switch
                checked={state.closeToTray}
                onCheckedChange={(v) => setState({ ...state, closeToTray: v })}
              />
            </div>
          </div>
        </section>

        {/* 2. Multi-source & Content-Type Routing */}
        <section className="grid grid-cols-1 gap-8 py-16 md:grid-cols-12 lg:py-24">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">多源路由</h2>
          </div>
          <div className="space-y-6 md:col-span-8">
            <div className="space-y-3">
              <div className="flex flex-wrap gap-1.5 border-b border-border pb-3">
                {CONTENT_TYPES.map((ct) => {
                  const active = activeRouteType === ct.key;
                  const count = (state.contentRoutes[ct.key] ?? []).length;
                  return (
                    <button
                      key={ct.key}
                      type="button"
                      onClick={() => setActiveRouteType(ct.key)}
                      className={cn(
                        "relative inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs transition-colors cursor-pointer",
                        active ? "text-background" : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {active && (
                        <motion.span
                          layoutId="route-type-pill"
                          transition={PILL_SPRING}
                          className="absolute inset-0 rounded-full bg-foreground"
                        />
                      )}
                      <span className="relative z-10">{ct.label}</span>
                      <span className="relative z-10 font-mono text-[10px] opacity-70">
                        {count}
                      </span>
                    </button>
                  );
                })}
              </div>

              <div className="flex flex-wrap gap-2 pt-1">
                {sites.map((s) => {
                  const list = state.contentRoutes[activeRouteType] ?? [];
                  const idx = list.indexOf(s.name);
                  const active = idx >= 0;
                  return (
                    <button
                      key={s.name}
                      type="button"
                      onClick={() => toggleRouteSite(activeRouteType, s.name)}
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors cursor-pointer",
                        active
                          ? "border-accent bg-accent/12 text-accent"
                          : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                      )}
                    >
                      {active && (
                        <span className="font-mono text-[10px] font-semibold">{idx + 1}</span>
                      )}
                      <span>{s.displayName}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="divide-y divide-border/60 border-t border-border pt-3">
              {renderSiteRow("标题优先", "titlePriority")}
              {renderSiteRow("海报优先", "posterPriority")}
              {renderSiteRow("演员优先", "actorsPriority")}
              {renderSiteRow("标签优先", "tagsPriority")}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5">
              <span className="text-sm text-foreground">本地缓存资源</span>
              <div className="flex flex-wrap gap-2">
                {RESOURCE_OPTIONS.map((opt) => {
                  const active = state.downloadResources.includes(opt.value);
                  return (
                    <button
                      key={opt.value}
                      type="button"
                      onClick={() => toggleOrderedItem("downloadResources", opt.value)}
                      className={cn(
                        "rounded-full border px-3 py-1 text-xs transition-colors cursor-pointer",
                        active
                          ? "border-accent bg-accent/12 text-accent"
                          : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                      )}
                    >
                      {opt.label}
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
        </section>

        {/* 3. Watermark */}
        <section className="grid grid-cols-1 gap-8 py-16 md:grid-cols-12 lg:py-24">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">封面水印</h2>
          </div>
          <div className="space-y-6 md:col-span-8">
            <div className="flex items-center justify-between">
              <span className="text-sm text-foreground">整理时叠加角标</span>
              <Switch
                checked={state.watermarkEnabled}
                onCheckedChange={(v) => setState({ ...state, watermarkEnabled: v })}
              />
            </div>
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">位置</label>
                <Select
                  value={state.watermarkPosition}
                  onValueChange={(value) => setState({ ...state, watermarkPosition: value })}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="top-left">左上</SelectItem>
                    <SelectItem value="top-right">右上</SelectItem>
                    <SelectItem value="bottom-left">左下</SelectItem>
                    <SelectItem value="bottom-right">右下</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">高度比例</label>
                <Input
                  type="number"
                  min={0.03}
                  max={0.25}
                  step={0.01}
                  value={state.watermarkScale}
                  onChange={(e) =>
                    setState({
                      ...state,
                      watermarkScale: Number(e.target.value) || DEFAULT_SETTINGS.watermarkScale,
                    })
                  }
                  className="font-mono"
                />
              </div>
            </div>
          </div>
        </section>

        {/* 4. Emby / Jellyfin Media Server */}
        <section className="grid grid-cols-1 gap-8 py-16 md:grid-cols-12 lg:py-24">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">媒体服务器</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">类型</label>
                <Select
                  value={state.msType}
                  onValueChange={(value) => setState({ ...state, msType: value })}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="">未启用</SelectItem>
                    <SelectItem value="emby">Emby</SelectItem>
                    <SelectItem value="jellyfin">Jellyfin</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="sm:col-span-2">
                <label className="mb-2 block text-xs text-muted-foreground">服务地址</label>
                <Input
                  value={state.msUrl}
                  onChange={(e) => setState({ ...state, msUrl: e.target.value })}
                  placeholder="http://127.0.0.1:8096"
                  className="font-mono text-xs"
                />
              </div>
            </div>
            <div>
              <label className="mb-2 block text-xs text-muted-foreground">API Key</label>
              <Input
                type="password"
                value={state.msApiKey}
                onChange={(e) => setState({ ...state, msApiKey: e.target.value })}
                placeholder="管理员 API Key"
                className="font-mono text-xs"
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-4 pt-1">
              <div className="flex items-center gap-3">
                <Switch
                  checked={state.msNotifyOnOrganize}
                  onCheckedChange={(v) => setState({ ...state, msNotifyOnOrganize: v })}
                />
                <span className="text-sm text-foreground">整理完成后自动刷新媒体库</span>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void handleTestMediaServer()}
                disabled={testingMS}
              >
                {testingMS ? "测试中..." : "测试连接"}
              </Button>
            </div>
          </div>
        </section>

        {/* 5. Site Connectivity Diagnostics */}
        <ConnectivitySection
          totalSites={sites.length}
          testingBatch={testingBatch}
          results={batchResults}
          onTestRoute={() => void handleTestBatch(state.contentRoutes[activeRouteType] ?? [])}
          onTestAll={() => void handleTestBatch([])}
          onRetestOne={(siteName) => void handleTestSite(siteName)}
        />

        {/* 6. Site Mirrors & Credentials */}
        <section className="grid grid-cols-1 gap-8 py-16 md:grid-cols-12 lg:py-24">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">站点凭证</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">站点</label>
                <Select
                  value={credSite}
                  onValueChange={(value) => {
                    setCredSite(value);
                    setSiteCheckResult(null);
                  }}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {sites.map((s) => (
                      <SelectItem key={s.name} value={s.name}>
                        {s.displayName}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="sm:col-span-2">
                <label className="mb-2 block text-xs text-muted-foreground">自定义镜像</label>
                <Input
                  value={state.siteMirrors[credSite] ?? ""}
                  onChange={(e) =>
                    setState({
                      ...state,
                      siteMirrors: { ...state.siteMirrors, [credSite]: e.target.value },
                    })
                  }
                  placeholder={
                    sites.find((s) => s.name === credSite)?.defaultBaseUrl ?? "https://..."
                  }
                  className="font-mono text-xs"
                />
              </div>
            </div>
            <div>
              <label className="mb-2 block text-xs text-muted-foreground">
                {credSite === "theporndb" ? "API Token" : "Cookie"}
              </label>
              {credSite === "theporndb" ? (
                <Input
                  type="password"
                  value={state.siteTokens["theporndb"] ?? ""}
                  onChange={(e) =>
                    setState({
                      ...state,
                      siteTokens: { ...state.siteTokens, theporndb: e.target.value },
                    })
                  }
                  placeholder="Bearer Token"
                  className="font-mono text-xs"
                />
              ) : (
                <Input
                  type="password"
                  value={state.siteCookies[credSite] ?? ""}
                  onChange={(e) =>
                    setState({
                      ...state,
                      siteCookies: { ...state.siteCookies, [credSite]: e.target.value },
                    })
                  }
                  placeholder="可选"
                  className="font-mono text-xs"
                />
              )}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-4 pt-1">
              <span
                className={cn(
                  "font-mono text-xs",
                  siteCheckResult?.ok
                    ? "text-accent"
                    : siteCheckResult
                      ? "text-destructive"
                      : "text-muted-foreground",
                )}
              >
                {siteCheckResult && siteCheckResult.site === credSite
                  ? siteCheckResult.message
                  : ""}
              </span>
              <div className="flex flex-wrap items-center gap-2">
                {credSite !== "theporndb" &&
                  (browserSyncSite === null ? (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => void handleOpenSiteBrowser()}
                      disabled={openingBrowser}
                    >
                      {openingBrowser ? "打开中..." : "打开浏览器同步"}
                    </Button>
                  ) : (
                    <>
                      <Button
                        size="sm"
                        onClick={() => void handleSyncSiteBrowser()}
                        disabled={syncingBrowser}
                      >
                        {syncingBrowser ? "同步中..." : "同步并关闭"}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => void handleCloseSiteBrowser()}
                        disabled={syncingBrowser}
                      >
                        取消
                      </Button>
                    </>
                  ))}
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void handleTestSite()}
                  disabled={testingSite}
                >
                  {testingSite ? "测试中..." : "测试连通性"}
                </Button>
              </div>
            </div>
          </div>
        </section>

        {/* 6. ACP Assistant */}
        <AcpSection
          presets={acpPresets}
          preset={state.acpPreset}
          command={state.acpCommand}
          args={state.acpArgs}
          model={state.acpModel}
          env={state.acpEnv}
          onSelectPreset={(p) =>
            setState((prev) => ({
              ...prev,
              acpPreset: p.id,
              acpCommand: p.id === "custom" ? prev.acpCommand : p.command,
              acpArgs: p.id === "custom" ? prev.acpArgs : (p.args ?? []).join(" "),
            }))
          }
          onChangeCommand={(val) => setState({ ...state, acpCommand: val })}
          onChangeArgs={(val) => setState({ ...state, acpArgs: val })}
          onChangeModel={(val) => setState({ ...state, acpModel: val })}
          onChangeEnv={(val) => setState({ ...state, acpEnv: val })}
        />

        {/* 7. Colophon / Maintenance */}
        {appInfo && (
          <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12 md:py-16 lg:py-24">
            <div className="md:col-span-4">
              <h2 className="font-serif text-xl font-normal text-foreground">关于</h2>
            </div>
            <div className="space-y-5 md:col-span-8">
              <div className="space-y-3 text-xs">
                <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-border/60 pb-2.5">
                  <span className="text-muted-foreground">版本</span>
                  <div className="flex flex-wrap items-center gap-3">
                    <span className="font-mono text-foreground">
                      {appInfo.name} {appInfo.version}
                    </span>
                    {updateResult && !updateResult.hasUpdate && (
                      <span className="font-mono text-[11px] text-muted-foreground">已是最新</span>
                    )}
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-7 px-2.5 text-xs"
                      onClick={() => void handleCheckUpdate()}
                      disabled={checkingUpdate || downloadingUpdate}
                    >
                      {checkingUpdate ? "检查中..." : "检查更新"}
                    </Button>
                  </div>
                </div>

                {updateError && !updateResult?.hasUpdate && (
                  <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border bg-surface/60 px-3.5 py-2.5 text-xs">
                    <span className="text-muted-foreground">{updateError}</span>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-7 px-2.5 text-xs shrink-0"
                      onClick={() =>
                        openExternalUrl("https://github.com/wusongzhou/magpie/releases")
                      }
                    >
                      前往 GitHub
                    </Button>
                  </div>
                )}

                {updateResult?.hasUpdate && (
                  <div className="space-y-3 rounded-lg border border-border bg-surface/65 p-4">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="space-y-1">
                        <div className="flex flex-wrap items-baseline gap-2">
                          <span className="font-mono text-xs text-muted-foreground">
                            {updateResult.currentVersion}
                          </span>
                          <span className="text-muted-foreground/60">→</span>
                          <span className="font-mono text-sm font-medium text-secondary">
                            {updateResult.latestVersion}
                          </span>
                          {updateResult.size > 0 && (
                            <span className="font-mono text-[11px] text-muted-foreground">
                              {formatBytesMB(updateResult.size)}
                            </span>
                          )}
                        </div>
                        {updateResult.publishedAt && (
                          <div className="font-mono text-[11px] text-muted-foreground/80">
                            发布于 {updateResult.publishedAt.slice(0, 10)}
                          </div>
                        )}
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        {downloadedApkPath &&
                          updateResult.assetName.toLowerCase().endsWith(".apk") && (
                            <Button
                              type="button"
                              size="sm"
                              className="h-7 px-3 text-xs"
                              onClick={() => triggerAndroidApkInstall(downloadedApkPath)}
                              disabled={downloadingUpdate}
                            >
                              立即安装
                            </Button>
                          )}
                        {updateResult.downloadUrl && (
                          <Button
                            type="button"
                            size="sm"
                            variant={downloadedApkPath ? "outline" : "default"}
                            className="h-7 px-3 text-xs"
                            onClick={() => void handleInstallUpdate()}
                            disabled={downloadingUpdate}
                          >
                            {downloadingUpdate
                              ? `下载中 ${downloadProgress?.percent ?? 0}%`
                              : updateResult.assetName.toLowerCase().endsWith(".apk")
                                ? downloadedApkPath
                                  ? "重新下载"
                                  : "下载并安装 APK"
                                : updateResult.isPortable
                                  ? "下载便携包"
                                  : "下载并更新"}
                          </Button>
                        )}
                        {updateResult.releaseUrl && (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="h-7 px-2.5 text-xs"
                            onClick={() => openExternalUrl(updateResult.releaseUrl)}
                          >
                            前往 GitHub
                          </Button>
                        )}
                      </div>
                    </div>

                    {downloadingUpdate && downloadProgress && (
                      <div className="space-y-1.5">
                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-border">
                          <div
                            className="h-full bg-secondary transition-[width] duration-150"
                            style={{
                              width: `${Math.min(100, Math.max(0, downloadProgress.percent))}%`,
                            }}
                          />
                        </div>
                        <div className="flex items-center justify-between font-mono text-[11px] text-muted-foreground tabular-nums">
                          <span>
                            {formatBytesMB(downloadProgress.downloaded)}
                            {downloadProgress.total > 0
                              ? ` / ${formatBytesMB(downloadProgress.total)}`
                              : ""}
                          </span>
                          <span>{downloadProgress.percent}%</span>
                        </div>
                      </div>
                    )}

                    <p className="text-[11px] leading-relaxed text-muted-foreground">
                      {updateResult.assetName.toLowerCase().endsWith(".apk")
                        ? "Android 首次更新需在系统设置中允许「安装未知应用」，授权返回后点击「立即安装」即可。"
                        : updateResult.isPortable
                          ? "便携版将下载 ZIP 压缩包并在完成后打开所在目录，请解压覆盖原程序。"
                          : "MSI 将自动关闭当前窗口、保留个人数据并原地覆盖升级，完成后自动重启 Magpie。"}
                    </p>

                    {updateResult.notes && (
                      <p className="max-h-28 overflow-y-auto border-t border-border/70 pt-2.5 whitespace-pre-wrap text-xs leading-relaxed text-muted-foreground">
                        {updateResult.notes}
                      </p>
                    )}
                  </div>
                )}

                {[
                  { label: "运行时", value: appInfo.goVersion },
                  { label: "数据目录", value: appInfo.dataDir },
                  { label: "数据库", value: appInfo.dbPath },
                ].map((row) => (
                  <div
                    key={row.label}
                    className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b border-border/60 pb-2.5 last:border-0"
                  >
                    <span className="shrink-0 text-muted-foreground">{row.label}</span>
                    <span className="break-all text-right font-mono text-foreground">
                      {row.value}
                    </span>
                  </div>
                ))}
              </div>
              <div>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void handleCleanup()}
                  disabled={cleaning}
                >
                  {cleaning ? "清理中..." : "清理未引用图片缓存"}
                </Button>
              </div>
            </div>
          </section>
        )}
      </div>
    </div>
  );
}
