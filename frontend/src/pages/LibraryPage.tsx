import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  App as AntdApp,
  Button,
  Card,
  Checkbox,
  Col,
  Empty,
  Input,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Tooltip,
  Typography,
} from "antd";
import {
  CloudDownloadOutlined,
  DeleteOutlined,
  FileOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { Events } from "@wailsio/runtime";
import { MetadataUpdated } from "../../bindings/events";
import {
  MetadataService,
  ScrapeService,
  SystemService,
  type DashboardStats,
  type MetadataItem,
  type SiteInfo,
} from "../../bindings/magpie/internal/app";

export default function LibraryPage() {
  const { message } = AntdApp.useApp();
  const navigate = useNavigate();

  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [items, setItems] = useState<MetadataItem[]>([]);
  const [total, setTotal] = useState(0);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(false);

  const [sites, setSites] = useState<SiteInfo[]>([]);
  const [createOpen, setCreateOpen] = useState(false);
  const [numbersInput, setNumbersInput] = useState("");
  const [scrapeNow, setScrapeNow] = useState(true);
  const [selectedSites, setSelectedSites] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);

  const loadData = useCallback(
    async (searchText: string) => {
      setLoading(true);
      try {
        const [dash, list] = await Promise.all([
          SystemService.GetDashboardStats(),
          MetadataService.List({
            keyword: searchText,
            contentType: "",
            page: 1,
            pageSize: 48,
          }),
        ]);
        setStats(dash);
        setItems(list.items ?? []);
        setTotal(list.total);
      } catch (err) {
        message.error(`加载片库失败: ${String(err)}`);
      } finally {
        setLoading(false);
      }
    },
    [message],
  );

  useEffect(() => {
    void loadData("");
    void (async () => {
      try {
        const list = await ScrapeService.ListSites();
        setSites(list ?? []);
      } catch (err) {
        console.error("Failed to list sites:", err);
      }
    })();
  }, [loadData]);

  useEffect(() => {
    const off = Events.On(MetadataUpdated, () => {
      void loadData(keyword);
    });
    return () => {
      off();
    };
  }, [keyword, loadData]);

  const handleSubmitNumbers = async () => {
    const lines = numbersInput
      .split(/\r?\n/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (lines.length === 0) {
      message.warning("请至少输入一个番号");
      return;
    }

    setSubmitting(true);
    try {
      if (scrapeNow) {
        const tasks = await ScrapeService.ScrapeBatch(lines, selectedSites, false);
        message.success(`已提交 ${tasks?.length ?? lines.length} 个刮削任务`);
      } else {
        for (const num of lines) {
          await MetadataService.CreateStub(num);
        }
        message.success(`已录入 ${lines.length} 个番号`);
      }
      setNumbersInput("");
      setCreateOpen(false);
      await loadData(keyword);
    } catch (err) {
      message.error(`提交失败: ${String(err)}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async (item: MetadataItem) => {
    try {
      await MetadataService.Delete(item.id);
      message.success(`已删除 ${item.number}`);
      await loadData(keyword);
    } catch (err) {
      message.error(`删除失败: ${String(err)}`);
    }
  };

  return (
    <div>
      {/* Editorial Hero Header */}
      <div className="mp-editorial-header">
        <div>
          <h1 className="mp-editorial-title">私人片库</h1>
          <p className="mp-editorial-subtitle">
            以番号为主键的多源元数据档案 · 本地留存、字段级择优与自动关联
          </p>
        </div>
        <Space size={10}>
          <Button
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => void loadData(keyword)}
          >
            刷新
          </Button>
          <Button
            type="primary"
            className="mp-btn-ink"
            icon={<PlusOutlined />}
            onClick={() => setCreateOpen(true)}
          >
            录入 / 刮削番号
          </Button>
        </Space>
      </div>

      {/* Warm Editorial Stat Strip */}
      <div className="mp-stat-strip">
        <div className="mp-stat-card">
          <div className="mp-stat-label">Metadata · 影片档案</div>
          <div className="mp-stat-value">{stats?.metadataCount ?? 0}</div>
        </div>
        <div className="mp-stat-card">
          <div className="mp-stat-label">Media Files · 本地视频</div>
          <div className="mp-stat-value">{stats?.mediaFileCount ?? 0}</div>
        </div>
        <div className="mp-stat-card">
          <div className="mp-stat-label">Resources · 缓存图像</div>
          <div className="mp-stat-value">{stats?.resourceCount ?? 0}</div>
        </div>
        <div className="mp-stat-card">
          <div className="mp-stat-label">Libraries · 媒体库</div>
          <div className="mp-stat-value">{stats?.libraryCount ?? 0}</div>
        </div>
      </div>

      {/* Minimal Search Bar */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 16,
          marginBottom: 24,
          flexWrap: "wrap",
        }}
      >
        <Input
          size="large"
          allowClear
          prefix={<SearchOutlined style={{ color: "var(--mp-ink-3)" }} />}
          placeholder="搜索番号、标题或制作商，按回车检索..."
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onPressEnter={() => void loadData(keyword)}
          style={{
            maxWidth: 420,
            borderRadius: 999,
            paddingInline: 16,
          }}
        />
        <Typography.Text style={{ color: "var(--mp-ink-3)", fontSize: 13 }}>
          共 {total} 条档案
        </Typography.Text>
      </div>

      {/* Poster Gallery */}
      {items.length === 0 ? (
        <Card style={{ padding: "48px 0", textAlign: "center" }}>
          <Empty
            description={
              <span style={{ color: "var(--mp-ink-2)" }}>
                {total === 0
                  ? "片库还是空的，点击右上角「录入 / 刮削番号」建立第一份影片档案"
                  : "没有找到匹配的影片档案"}
              </span>
            }
          />
        </Card>
      ) : (
        <Row gutter={[20, 24]}>
          {items.map((item) => {
            const imgSrc = item.posterLocalUrl || item.thumbLocalUrl;
            return (
              <Col key={item.id} xs={12} sm={8} md={6} lg={6} xl={4}>
                <div className="mp-poster-card">
                  <div
                    className="mp-poster-media"
                    onClick={() => navigate(`/metadata/${item.id}`)}
                  >
                    {imgSrc ? (
                      <img src={imgSrc} alt={item.number} />
                    ) : (
                      <div className="mp-poster-placeholder">
                        <span
                          className="mp-mono"
                          style={{ fontSize: 17, fontWeight: 600, color: "var(--mp-ink)" }}
                        >
                          {item.number}
                        </span>
                        <span style={{ fontSize: 12, color: "var(--mp-ink-3)" }}>
                          待刮削封面
                        </span>
                      </div>
                    )}
                    {item.mediaFileCount > 0 && (
                      <span
                        className="mp-pill-tag linked"
                        style={{
                          position: "absolute",
                          top: 10,
                          right: 10,
                          background: "rgba(250, 249, 245, 0.92)",
                          backdropFilter: "blur(6px)",
                        }}
                      >
                        <FileOutlined /> {item.mediaFileCount}
                      </span>
                    )}
                  </div>

                  <div
                    className="mp-poster-body"
                    onClick={() => navigate(`/metadata/${item.id}`)}
                    style={{ cursor: "pointer" }}
                  >
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        gap: 6,
                      }}
                    >
                      <span
                        className="mp-mono"
                        style={{ fontSize: 13, fontWeight: 600, color: "var(--mp-accent)" }}
                      >
                        {item.number}
                      </span>
                      {item.releaseDate && (
                        <span
                          className="mp-mono"
                          style={{ fontSize: 11, color: "var(--mp-ink-3)" }}
                        >
                          {item.releaseDate}
                        </span>
                      )}
                    </div>

                    <Typography.Paragraph
                      ellipsis={{ rows: 2, tooltip: item.title || item.number }}
                      style={{
                        margin: 0,
                        fontSize: 13,
                        lineHeight: 1.45,
                        color: "var(--mp-ink)",
                      }}
                    >
                      {item.title && item.title !== item.number ? item.title : "暂无标题"}
                    </Typography.Paragraph>

                    {item.studio && (
                      <Typography.Text
                        ellipsis
                        style={{ fontSize: 12, color: "var(--mp-ink-3)", marginTop: "auto" }}
                      >
                        {item.studio}
                      </Typography.Text>
                    )}
                  </div>

                  <div className="mp-poster-footer">
                    <span className="mp-pill-tag">{item.contentType}</span>
                    <Space size={2}>
                      <Tooltip title="刮削 / 补抓">
                        <Button
                          type="text"
                          size="small"
                          icon={<CloudDownloadOutlined />}
                          style={{ color: "var(--mp-ink-2)" }}
                          onClick={() =>
                            void ScrapeService.ScrapeNumber({
                              number: item.number,
                              sites: [],
                              forceRefetch: false,
                            }).then(() => message.success(`已提交刮削任务：${item.number}`))
                          }
                        />
                      </Tooltip>
                      <Popconfirm
                        title={`确定删除 ${item.number}？`}
                        description="仅删除元数据记录，不删除磁盘视频文件。"
                        onConfirm={() => void handleDelete(item)}
                      >
                        <Button
                          type="text"
                          size="small"
                          icon={<DeleteOutlined />}
                          style={{ color: "var(--mp-ink-3)" }}
                        />
                      </Popconfirm>
                    </Space>
                  </div>
                </div>
              </Col>
            );
          })}
        </Row>
      )}

      <Modal
        title={<span className="mp-serif" style={{ fontSize: 20 }}>录入 / 刮削番号</span>}
        open={createOpen}
        onOk={() => void handleSubmitNumbers()}
        onCancel={() => setCreateOpen(false)}
        confirmLoading={submitting}
        okText={scrapeNow ? "开始刮削" : "仅录入"}
        okButtonProps={{ className: "mp-btn-ink" }}
        destroyOnClose
      >
        <Space direction="vertical" size="middle" style={{ width: "100%", marginTop: 8 }}>
          <Input.TextArea
            rows={4}
            placeholder={"每行输入一个番号，例如：\nSSIS-001\nABP-123"}
            value={numbersInput}
            onChange={(e) => setNumbersInput(e.target.value)}
            className="mp-mono"
            autoFocus
          />
          <Checkbox
            checked={scrapeNow}
            onChange={(e) => setScrapeNow(e.target.checked)}
          >
            提交后立即多源刮削
          </Checkbox>
          {scrapeNow && (
            <Select
              mode="multiple"
              allowClear
              style={{ width: "100%" }}
              placeholder="留空则按设置中的默认站点优先级执行"
              value={selectedSites}
              onChange={setSelectedSites}
              options={sites.map((s) => ({
                value: s.name,
                label: `${s.displayName} (${s.name})`,
              }))}
            />
          )}
        </Space>
      </Modal>
    </div>
  );
}
