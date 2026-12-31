import { useEffect, useState } from "react";
import {
  App as AntdApp,
  Button,
  Card,
  Descriptions,
  Divider,
  Form,
  Input,
  InputNumber,
  Select,
  Space,
  Switch,
} from "antd";
import { SaveOutlined } from "@ant-design/icons";
import {
  ScrapeService,
  SettingsService,
  type AppInfo,
  type SiteInfo,
} from "../../bindings/magpie/internal/app";
import type { Config } from "../../bindings/magpie/internal/core/config";

interface SettingsPageProps {
  appInfo: AppInfo | null;
  onConfigUpdated: (cfg: Config) => void;
}

interface SettingsFormValues {
  theme: string;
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
}

export default function SettingsPage({
  appInfo,
  onConfigUpdated,
}: SettingsPageProps) {
  const { message } = AntdApp.useApp();
  const [form] = Form.useForm<SettingsFormValues>();
  const [saving, setSaving] = useState(false);
  const [sites, setSites] = useState<SiteInfo[]>([]);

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
        form.setFieldsValue({
          theme: cfg.app.theme,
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
        });
      } catch (err) {
        message.error(`加载配置失败: ${String(err)}`);
      }
    })();
  }, [form, message]);

  const handleSave = async (values: SettingsFormValues) => {
    setSaving(true);
    try {
      const fieldPriority: Record<string, string[]> = {};
      if (values.titlePriority?.length) fieldPriority["title"] = values.titlePriority;
      if (values.posterPriority?.length) fieldPriority["poster"] = values.posterPriority;
      if (values.actorsPriority?.length) fieldPriority["actors"] = values.actorsPriority;
      if (values.tagsPriority?.length) fieldPriority["tags"] = values.tagsPriority;

      const siteCookies: Record<string, string> = {};
      if (values.javdbCookie?.trim()) siteCookies["javdb"] = values.javdbCookie.trim();

      const siteMirrors: Record<string, string> = {};
      if (values.javdbMirror?.trim()) siteMirrors["javdb"] = values.javdbMirror.trim();
      if (values.javbusMirror?.trim()) siteMirrors["javbus"] = values.javbusMirror.trim();

      const nextCfg: Config = {
        app: {
          theme: values.theme,
          closeToTray: values.closeToTray,
        },
        network: {
          proxyUrl: values.proxyUrl.trim(),
          timeoutSeconds: values.timeoutSeconds || 30,
        },
        scraping: {
          siteOrder: values.siteOrder ?? [],
          fieldPriority,
          siteCookies,
          siteMirrors,
          downloadResources: values.downloadResources ?? [],
        },
        watermark: {
          enabled: values.watermarkEnabled ?? false,
          position: values.watermarkPosition || "top-left",
          scale: values.watermarkScale || 0.08,
        },
      };
      const saved = await SettingsService.UpdateConfig(nextCfg);
      onConfigUpdated(saved);
      message.success("配置已保存到 config.toml");
    } catch (err) {
      message.error(`保存失败: ${String(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const siteOptions = sites.map((s) => ({
    value: s.name,
    label: `${s.displayName} (${s.name})`,
  }));

  return (
    <div>
      <div className="mp-editorial-header">
        <div>
          <h1 className="mp-editorial-title">偏好设置</h1>
          <p className="mp-editorial-subtitle">
            配置代理网络、多源字段择优优先级、封面角标水印与站点凭证
          </p>
        </div>
      </div>

      <Space direction="vertical" size="large" style={{ width: "100%", maxWidth: 840 }}>
      <Card title={<span className="mp-serif" style={{ fontSize: 18 }}>应用与刮削设置</span>}>
        <Form
          form={form}
          layout="vertical"
          onFinish={(vals) => void handleSave(vals)}
        >
          <Form.Item label="界面主题" name="theme">
            <Select
              options={[
                { value: "light", label: "浅色 (Light)" },
                { value: "dark", label: "深色 (Dark)" },
              ]}
            />
          </Form.Item>
          <Form.Item
            label="关闭窗口时最小化到系统托盘"
            name="closeToTray"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>

          <Divider orientation="left">网络与代理</Divider>
          <Form.Item label="HTTP / SOCKS5 代理地址" name="proxyUrl">
            <Input placeholder="例如：http://127.0.0.1:7890 或 socks5://127.0.0.1:7890" />
          </Form.Item>
          <Form.Item label="网络超时（秒）" name="timeoutSeconds">
            <InputNumber min={5} max={300} style={{ width: 160 }} />
          </Form.Item>

          <Divider orientation="left">多源站点与字段级择优</Divider>
          <Form.Item label="全局站点优先级（按选择顺序优先）" name="siteOrder">
            <Select mode="multiple" options={siteOptions} />
          </Form.Item>
          <Form.Item label="标题 (title) 字段专属优先级（留空跟随全局）" name="titlePriority">
            <Select mode="multiple" allowClear options={siteOptions} />
          </Form.Item>
          <Form.Item label="海报 (poster) 字段专属优先级（留空跟随全局）" name="posterPriority">
            <Select mode="multiple" allowClear options={siteOptions} />
          </Form.Item>
          <Form.Item label="演员 (actors) 字段专属优先级（留空跟随全局）" name="actorsPriority">
            <Select mode="multiple" allowClear options={siteOptions} />
          </Form.Item>
          <Form.Item label="标签 (tags) 字段专属优先级（留空跟随全局）" name="tagsPriority">
            <Select mode="multiple" allowClear options={siteOptions} />
          </Form.Item>

          <Form.Item label="刮削时下载资源到本地缓存" name="downloadResources">
            <Select
              mode="multiple"
              options={[
                { value: "poster", label: "海报 (poster)" },
                { value: "thumb", label: "封面 (thumb)" },
                { value: "extrafanart", label: "剧照 (extrafanart)" },
              ]}
            />
          </Form.Item>

          <Divider orientation="left">整理封面角标水印（不修改缓存原图）</Divider>
          <Form.Item
            label="整理落盘时叠加中字 / 无码 / 破解 / 分辨率角标"
            name="watermarkEnabled"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
          <Space size="large" wrap>
            <Form.Item label="角标位置" name="watermarkPosition">
              <Select
                style={{ width: 180 }}
                options={[
                  { value: "top-left", label: "左上角" },
                  { value: "top-right", label: "右上角" },
                  { value: "bottom-left", label: "左下角" },
                  { value: "bottom-right", label: "右下角" },
                ]}
              />
            </Form.Item>
            <Form.Item label="角标高度比例（0.03 ~ 0.25）" name="watermarkScale">
              <InputNumber min={0.03} max={0.25} step={0.01} style={{ width: 160 }} />
            </Form.Item>
          </Space>

          <Divider orientation="left">站点镜像与 Cookie（可选）</Divider>
          <Form.Item label="JavDB 自定义镜像地址" name="javdbMirror">
            <Input placeholder="默认 https://javdb.com" />
          </Form.Item>
          <Form.Item label="JavDB Cookie（用于无码条目或防限流）" name="javdbCookie">
            <Input.Password placeholder="可选：填入浏览器 Cookie 字符串" />
          </Form.Item>
          <Form.Item label="JavBus 自定义镜像地址" name="javbusMirror">
            <Input placeholder="默认 https://www.javbus.com" />
          </Form.Item>

          <Form.Item style={{ marginBottom: 0 }}>
            <Button
              type="primary"
              className="mp-btn-ink"
              htmlType="submit"
              icon={<SaveOutlined />}
              loading={saving}
            >
              保存设置
            </Button>
          </Form.Item>
        </Form>
      </Card>

      {appInfo && (
        <Card title={<span className="mp-serif" style={{ fontSize: 18 }}>运行环境信息</span>}>
          <Descriptions column={1} size="small" bordered>
            <Descriptions.Item label="应用版本">
              <span className="mp-mono">{appInfo.name} v{appInfo.version}</span>
            </Descriptions.Item>
            <Descriptions.Item label="Go 版本">
              <span className="mp-mono">{appInfo.goVersion}</span>
            </Descriptions.Item>
            <Descriptions.Item label="数据目录">
              <span className="mp-mono">{appInfo.dataDir}</span>
            </Descriptions.Item>
            <Descriptions.Item label="数据库路径">
              <span className="mp-mono">{appInfo.dbPath}</span>
            </Descriptions.Item>
          </Descriptions>
        </Card>
      )}
      </Space>
    </div>
  );
}
