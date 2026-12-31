import { useEffect, useState } from "react";
import { toast } from "sonner";
import {
  AcpService,
  ScrapeService,
  SettingsService,
  SystemService,
  type ACPPreset,
  type AppInfo,
  type SiteCheckResult,
  type SiteInfo,
} from "../../bindings/magpie/internal/app";
import type { Config } from "../../bindings/magpie/internal/core/config";
import { Button } from "../components/ui/button";
import { Input, NativeSelect } from "../components/ui/input";
import { Switch } from "../components/ui/switch";
import { cn } from "../lib/utils";

interface SettingsPageProps {
  appInfo: AppInfo | null;
}

interface SettingsState {
  closeToTray: boolean;
  proxyUrl: string;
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
  acpEnv: string;
}

const CONTENT_TYPES = [
  { key: "censored", label: "有码" },
  { key: "uncensored", label: "无码" },
  { key: "fc2", label: "FC2" },
  { key: "amateur", label: "素人" },
  { key: "chinese", label: "国产" },
  { key: "western", label: "欧美" },
  { key: "hentai", label: "里番" },
];

const DOWNLOAD_OPTIONS = [
  { value: "poster", label: "海报" },
  { value: "thumb", label: "封面" },
  { value: "extrafanart", label: "剧照" },
];

export default function SettingsPage({ appInfo }: SettingsPageProps) {
  const [saving, setSaving] = useState(false);
  const [testingMS, setTestingMS] = useState(false);
  const [testingSite, setTestingSite] = useState(false);
  const [testingBatch, setTestingBatch] = useState(false);
  const [siteCheckResult, setSiteCheckResult] = useState<SiteCheckResult | null>(null);
  const [batchResults, setBatchResults] = useState<SiteCheckResult[]>([]);
  const [cleaning, setCleaning] = useState(false);
  const [sites, setSites] = useState<SiteInfo[]>([]);
  const [acpPresets, setAcpPresets] = useState<ACPPreset[]>([]);
  const [activeRouteType, setActiveRouteType] = useState<string>("censored");
  const [credSite, setCredSite] = useState<string>("javdb");
  const [state, setState] = useState<SettingsState>({
    closeToTray: true,
    proxyUrl: "",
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
    acpEnv: "",
  });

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
        const toStringMap = (m?: { [_: string]: string | undefined } | null): Record<string, string> => {
          const out: Record<string, string> = {};
          if (!m) return out;
          for (const [k, v] of Object.entries(m)) {
            if (typeof v === "string") out[k] = v;
          }
          return out;
        };
        const toRoutesMap = (m?: { [_: string]: string[] | null | undefined } | null): Record<string, string[]> => {
          const out: Record<string, string[]> = {};
          if (!m) return out;
          for (const [k, v] of Object.entries(m)) {
            out[k] = Array.isArray(v) ? v : [];
          }
          return out;
        };
        setState({
          closeToTray: cfg.app.closeToTray,
          proxyUrl: cfg.network.proxyUrl,
          timeoutSeconds: cfg.network.timeoutSeconds,
          siteOrder: cfg.scraping.siteOrder ?? ["dmm", "javdb", "javbus", "jav321"],
          contentRoutes: toRoutesMap(cfg.scraping.contentRoutes),
          titlePriority: fp["title"] ?? [],
          posterPriority: fp["poster"] ?? [],
          actorsPriority: fp["actors"] ?? [],
          tagsPriority: fp["tags"] ?? [],
          siteCookies: toStringMap(cfg.scraping.siteCookies),
          siteTokens: toStringMap(cfg.scraping.siteTokens),
          siteMirrors: toStringMap(cfg.scraping.siteMirrors),
          downloadResources: cfg.scraping.downloadResources ?? [],
          watermarkEnabled: cfg.watermark?.enabled ?? false,
          watermarkPosition: cfg.watermark?.position ?? "top-left",
          watermarkScale: cfg.watermark?.scale ?? 0.08,
          msType: cfg.mediaServer?.type ?? "",
          msUrl: cfg.mediaServer?.url ?? "",
          msApiKey: cfg.mediaServer?.apiKey ?? "",
          msNotifyOnOrganize: cfg.mediaServer?.notifyOnOrganize ?? false,
          acpPreset: cfg.acp?.preset ?? "codebuddy",
          acpCommand: cfg.acp?.command ?? "codebuddy",
          acpArgs: (cfg.acp?.args ?? []).join(" "),
          acpEnv: Object.entries(toStringMap(cfg.acp?.env))
            .map(([k, v]) => `${k}=${v}`)
            .join("\n"),
        });
      } catch (err) {
        toast.error(`加载失败: ${String(err)}`);
      }
    })();
  }, []);

  const toggleOrderedItem = (
    key: "siteOrder" | "titlePriority" | "posterPriority" | "actorsPriority" | "tagsPriority" | "downloadResources",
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
        },
        network: {
          proxyUrl: state.proxyUrl.trim(),
          timeoutSeconds: state.timeoutSeconds || 30,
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
          position: state.watermarkPosition || "top-left",
          scale: state.watermarkScale || 0.08,
        },
        mediaServer: {
          type: state.msType,
          url: state.msUrl.trim(),
          apiKey: state.msApiKey.trim(),
          notifyOnOrganize: state.msNotifyOnOrganize,
        },
        acp: {
          preset: state.acpPreset || "codebuddy",
          command: state.acpCommand.trim(),
          args: state.acpArgs
            .trim()
            .split(/\s+/)
            .filter(Boolean),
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
                {active && (
                  <span className="font-mono text-[10px] font-semibold">{idx + 1}</span>
                )}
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
      <div className="flex items-end justify-between border-b border-border pb-6">
        <h1 className="font-serif text-4xl font-normal tracking-tight text-foreground">
          设置
        </h1>
        <Button onClick={() => void handleSave()} disabled={saving}>
          {saving ? "保存中..." : "保存"}
        </Button>
      </div>

      {/* Swiss 12-Column Hairline Sections */}
      <div className="divide-y divide-border">
        {/* 1. General & Network */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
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
                    setState({ ...state, timeoutSeconds: Number(e.target.value) || 30 })
                  }
                  className="font-mono"
                />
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
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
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
                        "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs transition-colors cursor-pointer",
                        active
                          ? "bg-foreground text-background"
                          : "text-muted-foreground hover:text-foreground",
                      )}
                    >
                      <span>{ct.label}</span>
                      <span className="font-mono text-[10px] opacity-70">{count}</span>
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
                {DOWNLOAD_OPTIONS.map((opt) => {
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
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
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
                <NativeSelect
                  value={state.watermarkPosition}
                  onChange={(e) => setState({ ...state, watermarkPosition: e.target.value })}
                >
                  <option value="top-left">左上</option>
                  <option value="top-right">右上</option>
                  <option value="bottom-left">左下</option>
                  <option value="bottom-right">右下</option>
                </NativeSelect>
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
                    setState({ ...state, watermarkScale: Number(e.target.value) || 0.08 })
                  }
                  className="font-mono"
                />
              </div>
            </div>
          </div>
        </section>

        {/* 4. Emby / Jellyfin Media Server */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">媒体服务器</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">类型</label>
                <NativeSelect
                  value={state.msType}
                  onChange={(e) => setState({ ...state, msType: e.target.value })}
                >
                  <option value="">未启用</option>
                  <option value="emby">Emby</option>
                  <option value="jellyfin">Jellyfin</option>
                </NativeSelect>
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
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">站点连通性</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    void handleTestBatch(state.contentRoutes[activeRouteType] ?? [])
                  }
                  disabled={testingBatch}
                >
                  {testingBatch ? "测试中..." : "测试当前路由"}
                </Button>
                <Button
                  size="sm"
                  onClick={() => void handleTestBatch([])}
                  disabled={testingBatch}
                >
                  {testingBatch ? "测试中..." : `测试全部 ${sites.length} 站`}
                </Button>
              </div>
              {batchResults.length > 0 && (
                <span className="font-mono text-xs text-muted-foreground">
                  可达 {batchResults.filter((r) => r.ok).length} / {batchResults.length}
                </span>
              )}
            </div>

            {batchResults.length > 0 && (
              <div className="grid grid-cols-1 gap-x-8 gap-y-2 border-t border-border pt-4 sm:grid-cols-2">
                {batchResults.map((res) => (
                  <button
                    key={res.site}
                    type="button"
                    title={`${res.url}（点击重测）`}
                    onClick={() => void handleTestSite(res.site)}
                    className="flex items-center justify-between gap-3 border-b border-border/50 py-2 text-left transition-colors hover:bg-muted/30 cursor-pointer"
                  >
                    <span className="flex items-center gap-2 truncate text-xs text-foreground">
                      <span
                        className={cn(
                          "h-1.5 w-1.5 shrink-0 rounded-full",
                          res.ok ? "bg-emerald-600" : "bg-destructive",
                        )}
                      />
                      <span className="truncate">{res.displayName}</span>
                    </span>
                    <span
                      className={cn(
                        "max-w-[170px] truncate font-mono text-[11px]",
                        res.ok ? "text-muted-foreground" : "text-destructive",
                      )}
                    >
                      {res.message}
                    </span>
                  </button>
                ))}
              </div>
            )}
          </div>
        </section>

        {/* 6. Site Mirrors & Credentials */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">站点凭证</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">站点</label>
                <NativeSelect
                  value={credSite}
                  onChange={(e) => {
                    setCredSite(e.target.value);
                    setSiteCheckResult(null);
                  }}
                >
                  {sites.map((s) => (
                    <option key={s.name} value={s.name}>
                      {s.displayName}
                    </option>
                  ))}
                </NativeSelect>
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
        </section>

        {/* 6. ACP Assistant */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">ACP 助理</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="flex flex-wrap gap-2">
              {acpPresets.map((p) => {
                const active = state.acpPreset === p.id;
                return (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() =>
                      setState((prev) => ({
                        ...prev,
                        acpPreset: p.id,
                        acpCommand: p.id === "custom" ? prev.acpCommand : p.command,
                        acpArgs: p.id === "custom" ? prev.acpArgs : (p.args ?? []).join(" "),
                      }))
                    }
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors cursor-pointer",
                      active
                        ? "border-accent bg-accent/12 text-accent"
                        : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                    )}
                  >
                    <span>{p.name}</span>
                    {p.id !== "custom" && (
                      <span
                        className={cn(
                          "h-1.5 w-1.5 rounded-full",
                          p.installed ? "bg-emerald-600" : "bg-muted-foreground/40",
                        )}
                      />
                    )}
                  </button>
                );
              })}
            </div>

            <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">启动命令</label>
                <Input
                  value={state.acpCommand}
                  onChange={(e) => setState({ ...state, acpCommand: e.target.value })}
                  placeholder="codebuddy"
                  className="font-mono text-xs"
                />
              </div>
              <div className="sm:col-span-2">
                <label className="mb-2 block text-xs text-muted-foreground">命令参数</label>
                <Input
                  value={state.acpArgs}
                  onChange={(e) => setState({ ...state, acpArgs: e.target.value })}
                  placeholder="--acp"
                  className="font-mono text-xs"
                />
              </div>
            </div>

            <div>
              <label className="mb-2 block text-xs text-muted-foreground">
                附加环境变量（每行 KEY=VALUE）
              </label>
              <Input
                value={state.acpEnv}
                onChange={(e) => setState({ ...state, acpEnv: e.target.value })}
                placeholder="可选"
                className="font-mono text-xs"
              />
            </div>
          </div>
        </section>

        {/* 7. Colophon / Maintenance */}
        {appInfo && (
          <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
            <div className="md:col-span-4">
              <h2 className="font-serif text-xl font-normal text-foreground">关于</h2>
            </div>
            <div className="space-y-5 md:col-span-8">
              <div className="space-y-3 text-xs">
                {[
                  { label: "版本", value: `${appInfo.name} ${appInfo.version}` },
                  { label: "运行时", value: appInfo.goVersion },
                  { label: "数据目录", value: appInfo.dataDir },
                  { label: "数据库", value: appInfo.dbPath },
                ].map((row) => (
                  <div
                    key={row.label}
                    className="flex items-baseline justify-between gap-4 border-b border-border/60 pb-2.5 last:border-0"
                  >
                    <span className="text-muted-foreground">{row.label}</span>
                    <span className="font-mono text-foreground">{row.value}</span>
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
