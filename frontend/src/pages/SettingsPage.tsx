import { useEffect, useState } from "react";
import { toast } from "sonner";
import {
  ScrapeService,
  SettingsService,
  SystemService,
  type AppInfo,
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
  titlePriority: string[];
  posterPriority: string[];
  actorsPriority: string[];
  tagsPriority: string[];
  javdbCookie: string;
  javdbMirror: string;
  javbusMirror: string;
  downloadResources: string[];
  watermarkEnabled: boolean;
  watermarkPosition: string;
  watermarkScale: number;
  msType: string;
  msUrl: string;
  msApiKey: string;
  msNotifyOnOrganize: boolean;
}

const DOWNLOAD_OPTIONS = [
  { value: "poster", label: "海报" },
  { value: "thumb", label: "封面" },
  { value: "extrafanart", label: "剧照" },
];

export default function SettingsPage({ appInfo }: SettingsPageProps) {
  const [saving, setSaving] = useState(false);
  const [testingMS, setTestingMS] = useState(false);
  const [cleaning, setCleaning] = useState(false);
  const [sites, setSites] = useState<SiteInfo[]>([]);
  const [state, setState] = useState<SettingsState>({
    closeToTray: true,
    proxyUrl: "",
    timeoutSeconds: 30,
    siteOrder: ["javdb", "javbus"],
    titlePriority: [],
    posterPriority: [],
    actorsPriority: [],
    tagsPriority: [],
    javdbCookie: "",
    javdbMirror: "",
    javbusMirror: "",
    downloadResources: ["poster", "thumb"],
    watermarkEnabled: false,
    watermarkPosition: "top-left",
    watermarkScale: 0.08,
    msType: "",
    msUrl: "",
    msApiKey: "",
    msNotifyOnOrganize: false,
  });

  useEffect(() => {
    void (async () => {
      try {
        const [cfg, siteList] = await Promise.all([
          SettingsService.GetConfig(),
          ScrapeService.ListSites(),
        ]);
        setSites(siteList ?? []);
        const fp = cfg.scraping.fieldPriority ?? {};
        const cookies = cfg.scraping.siteCookies ?? {};
        const mirrors = cfg.scraping.siteMirrors ?? {};
        setState({
          closeToTray: cfg.app.closeToTray,
          proxyUrl: cfg.network.proxyUrl,
          timeoutSeconds: cfg.network.timeoutSeconds,
          siteOrder: cfg.scraping.siteOrder ?? ["javdb", "javbus"],
          titlePriority: fp["title"] ?? [],
          posterPriority: fp["poster"] ?? [],
          actorsPriority: fp["actors"] ?? [],
          tagsPriority: fp["tags"] ?? [],
          javdbCookie: cookies["javdb"] ?? "",
          javdbMirror: mirrors["javdb"] ?? "",
          javbusMirror: mirrors["javbus"] ?? "",
          downloadResources: cfg.scraping.downloadResources ?? [],
          watermarkEnabled: cfg.watermark?.enabled ?? false,
          watermarkPosition: cfg.watermark?.position ?? "top-left",
          watermarkScale: cfg.watermark?.scale ?? 0.08,
          msType: cfg.mediaServer?.type ?? "",
          msUrl: cfg.mediaServer?.url ?? "",
          msApiKey: cfg.mediaServer?.apiKey ?? "",
          msNotifyOnOrganize: cfg.mediaServer?.notifyOnOrganize ?? false,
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

  const handleSave = async () => {
    setSaving(true);
    try {
      const fieldPriority: Record<string, string[]> = {};
      if (state.titlePriority.length) fieldPriority["title"] = state.titlePriority;
      if (state.posterPriority.length) fieldPriority["poster"] = state.posterPriority;
      if (state.actorsPriority.length) fieldPriority["actors"] = state.actorsPriority;
      if (state.tagsPriority.length) fieldPriority["tags"] = state.tagsPriority;

      const siteCookies: Record<string, string> = {};
      if (state.javdbCookie.trim()) siteCookies["javdb"] = state.javdbCookie.trim();

      const siteMirrors: Record<string, string> = {};
      if (state.javdbMirror.trim()) siteMirrors["javdb"] = state.javdbMirror.trim();
      if (state.javbusMirror.trim()) siteMirrors["javbus"] = state.javbusMirror.trim();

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
          fieldPriority,
          siteCookies,
          siteMirrors,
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
    return (
      <div className="flex flex-wrap items-center justify-between gap-3 py-2">
        <span className="text-sm text-foreground">{label}</span>
        <div className="flex flex-wrap gap-2">
          {sites.map((s) => {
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

        {/* 2. Multi-source & Field Priority */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">多源择优</h2>
          </div>
          <div className="space-y-4 md:col-span-8">
            <div className="divide-y divide-border/60">
              {renderSiteRow("全局顺序", "siteOrder")}
              {renderSiteRow("标题", "titlePriority")}
              {renderSiteRow("海报", "posterPriority")}
              {renderSiteRow("演员", "actorsPriority")}
              {renderSiteRow("标签", "tagsPriority")}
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

        {/* 5. Site Mirrors & Credentials */}
        <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
          <div className="md:col-span-4">
            <h2 className="font-serif text-xl font-normal text-foreground">站点凭证</h2>
          </div>
          <div className="space-y-5 md:col-span-8">
            <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">JavDB 镜像</label>
                <Input
                  value={state.javdbMirror}
                  onChange={(e) => setState({ ...state, javdbMirror: e.target.value })}
                  placeholder="https://javdb.com"
                  className="font-mono text-xs"
                />
              </div>
              <div>
                <label className="mb-2 block text-xs text-muted-foreground">JavBus 镜像</label>
                <Input
                  value={state.javbusMirror}
                  onChange={(e) => setState({ ...state, javbusMirror: e.target.value })}
                  placeholder="https://www.javbus.com"
                  className="font-mono text-xs"
                />
              </div>
            </div>
            <div>
              <label className="mb-2 block text-xs text-muted-foreground">JavDB Cookie</label>
              <Input
                type="password"
                value={state.javdbCookie}
                onChange={(e) => setState({ ...state, javdbCookie: e.target.value })}
                placeholder="可选"
                className="font-mono text-xs"
              />
            </div>
          </div>
        </section>

        {/* 6. Colophon / Maintenance */}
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
