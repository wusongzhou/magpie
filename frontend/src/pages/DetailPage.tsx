import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import {
  App as AntdApp,
  Button,
  Card,
  Col,
  Empty,
  Form,
  Image,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Select,
  Space,
  Spin,
  Table,
  Tabs,
  Tooltip,
  Typography,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ArrowLeftOutlined,
  CloudDownloadOutlined,
  DeleteOutlined,
  LockOutlined,
  ReloadOutlined,
  SaveOutlined,
  SyncOutlined,
  UnlockOutlined,
} from "@ant-design/icons";
import { Events } from "@wailsio/runtime";
import { MetadataUpdated } from "../../bindings/events";
import {
  MetadataService,
  ScrapeService,
  type MetadataDetail,
  type RawSourceSnapshot,
  type UpdateMetadataRequest,
} from "../../bindings/magpie/internal/app";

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

interface EditFormValues {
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
  const { message } = AntdApp.useApp();

  const [detail, setDetail] = useState<MetadataDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<EditFormValues>();

  const syncForm = useCallback(
    (d: MetadataDetail) => {
      form.setFieldsValue({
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
    },
    [form],
  );

  const loadDetail = useCallback(async () => {
    if (!Number.isFinite(numericId) || numericId <= 0) return;
    setLoading(true);
    try {
      const res = await MetadataService.GetByID(numericId);
      if (res) {
        setDetail(res);
        syncForm(res);
      }
    } catch (err) {
      message.error(`加载详情失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, [numericId, message, syncForm]);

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
    if (next.has(field)) {
      next.delete(field);
    } else {
      next.add(field);
    }
    try {
      const updated = await MetadataService.SetLockedFields(
        detail.item.id,
        Array.from(next),
      );
      if (updated) {
        setDetail(updated);
      }
    } catch (err) {
      message.error(`切换字段锁失败: ${String(err)}`);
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
        message.success(lockAll ? "已锁定全部字段" : "已解锁全部字段");
      }
    } catch (err) {
      message.error(`操作失败: ${String(err)}`);
    }
  };

  const handleSave = async (values: EditFormValues) => {
    if (!detail) return;
    const item = detail.item;
    const req = emptyUpdateReq();
    let changed = false;

    if (values.title !== item.title) {
      req.title = values.title;
      changed = true;
    }
    if (values.originalTitle !== item.originalTitle) {
      req.originalTitle = values.originalTitle;
      changed = true;
    }
    if (values.releaseDate !== item.releaseDate) {
      req.releaseDate = values.releaseDate;
      changed = true;
    }
    if ((values.runtime || 0) !== item.runtime) {
      req.runtime = values.runtime || 0;
      changed = true;
    }
    if (values.studio !== item.studio) {
      req.studio = values.studio;
      changed = true;
    }
    if (values.publisher !== item.publisher) {
      req.publisher = values.publisher;
      changed = true;
    }
    if (values.series !== item.series) {
      req.series = values.series;
      changed = true;
    }
    if (values.director !== item.director) {
      req.director = values.director;
      changed = true;
    }
    if (values.plot !== item.plot) {
      req.plot = values.plot;
      changed = true;
    }
    const prevActors = item.actors ?? [];
    if (JSON.stringify(values.actors ?? []) !== JSON.stringify(prevActors)) {
      req.actors = values.actors ?? [];
      changed = true;
    }
    const prevTags = item.tags ?? [];
    if (JSON.stringify(values.tags ?? []) !== JSON.stringify(prevTags)) {
      req.tags = values.tags ?? [];
      changed = true;
    }

    if (!changed) {
      message.info("没有字段发生变更");
      return;
    }

    setSaving(true);
    try {
      const updated = await MetadataService.UpdateFields(detail.item.id, req);
      if (updated) {
        setDetail(updated);
        syncForm(updated);
        message.success("已保存修改，并自动锁定已编辑字段");
      }
    } catch (err) {
      message.error(`保存失败: ${String(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const handleScrape = async (forceRefetch: boolean) => {
    if (!detail) return;
    try {
      await ScrapeService.ScrapeNumber({
        number: detail.item.number,
        sites: [],
        forceRefetch,
      });
      message.success(
        forceRefetch
          ? `已提交强制重抓任务：${detail.item.number}`
          : `已提交刮削/补抓任务：${detail.item.number}`,
      );
    } catch (err) {
      message.error(`提交任务失败: ${String(err)}`);
    }
  };

  const handleReaggregate = async () => {
    if (!detail) return;
    try {
      const updated = await ScrapeService.Reaggregate(detail.item.id);
      if (updated) {
        setDetail(updated);
        syncForm(updated);
        message.success("已按当前优先级完成离线重新聚合");
      }
    } catch (err) {
      message.error(`重新聚合失败: ${String(err)}`);
    }
  };

  const handleDelete = async () => {
    if (!detail) return;
    try {
      await MetadataService.Delete(detail.item.id);
      message.success(`已删除 ${detail.item.number}`);
      navigate("/");
    } catch (err) {
      message.error(`删除失败: ${String(err)}`);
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
        message.success(`已采纳 ${src.site} 的值并锁定该字段`);
      }
    } catch (err) {
      message.error(`采纳失败: ${String(err)}`);
    }
  };

  const renderFieldLabel = (label: string, fieldKey: string) => {
    const src = detail?.item.fieldSources?.[fieldKey];
    const isLocked = lockedSet.has(fieldKey);
    return (
      <Space size={8}>
        <span style={{ fontWeight: 500 }}>{label}</span>
        {src && (
          <span className={`mp-pill-tag mp-mono ${src === "manual" ? "accent" : ""}`}>
            {src}
          </span>
        )}
        <Tooltip title={isLocked ? "已锁定（点击解锁）" : "未锁定（点击锁定）"}>
          <Button
            type="text"
            size="small"
            icon={
              isLocked ? (
                <LockOutlined style={{ color: "var(--mp-accent)" }} />
              ) : (
                <UnlockOutlined style={{ color: "var(--mp-ink-3)" }} />
              )
            }
            onClick={(e) => {
              e.preventDefault();
              void toggleLock(fieldKey);
            }}
          />
        </Tooltip>
      </Space>
    );
  };

  if (loading && !detail) {
    return (
      <div style={{ textAlign: "center", padding: 80 }}>
        <Spin size="large" />
      </div>
    );
  }

  if (!detail) {
    return (
      <Card>
        <Empty description="未找到该元数据条目">
          <Button type="primary" className="mp-btn-ink" onClick={() => navigate("/")}>
            返回片库
          </Button>
        </Empty>
      </Card>
    );
  }

  const { item } = detail;
  const coverSrc = item.thumbLocalUrl || item.posterLocalUrl;
  const posterSrc = item.posterLocalUrl;
  const sources = detail.sources ?? [];

  type CompareRow = {
    key: string;
    label: string;
    current: string;
  };
  const compareFields: CompareRow[] = [
    { key: "title", label: "标题", current: item.title },
    { key: "release_date", label: "发行日期", current: item.releaseDate },
    { key: "runtime", label: "时长(分)", current: item.runtime ? String(item.runtime) : "" },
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
        return src.runtime ? String(src.runtime) : "";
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

  const compareColumns: ColumnsType<CompareRow> = [
    { title: "字段", dataIndex: "label", key: "label", width: 100 },
    {
      title: "当前聚合值",
      dataIndex: "current",
      key: "current",
      render: (val: string, row) => (
        <Space direction="vertical" size={4}>
          <span>{val || "-"}</span>
          {item.fieldSources?.[row.key] && (
            <span className="mp-pill-tag mp-mono">{item.fieldSources[row.key]}</span>
          )}
        </Space>
      ),
    },
    ...sources.map((src) => ({
      title: src.site.toUpperCase(),
      key: src.site,
      render: (_: unknown, row: CompareRow) => {
        const text = getSourceFieldText(src, row.key);
        return (
          <Space direction="vertical" size={4}>
            <span>{text || "-"}</span>
            {text && (
              <Button
                size="small"
                type="link"
                style={{ padding: 0, height: "auto" }}
                onClick={() => void adoptFromSource(row.key, src)}
              >
                采纳此值
              </Button>
            )}
          </Space>
        );
      },
    })),
  ];

  const allLocalStills = Object.values(detail.extrafanartLocal ?? {}).flatMap((v) => v ?? []);

  return (
    <div>
      {/* Editorial Dossier Header */}
      <div className="mp-editorial-header">
        <div>
          <Space size={10} style={{ marginBottom: 10 }}>
            <Button
              size="small"
              icon={<ArrowLeftOutlined />}
              onClick={() => navigate("/")}
            >
              返回片库
            </Button>
            <span className="mp-pill-tag accent mp-mono">{item.number}</span>
            <span className="mp-pill-tag">{item.contentType}</span>
            <span className={`mp-pill-tag ${item.mediaFileCount > 0 ? "linked" : ""}`}>
              {item.mediaFileCount} 个本地文件
            </span>
          </Space>
          <h1 className="mp-editorial-title" style={{ fontSize: 26 }}>
            {item.title || item.number}
          </h1>
        </div>

        <Space wrap size={8}>
          <Button icon={<ReloadOutlined />} onClick={() => void loadDetail()}>
            刷新
          </Button>
          <Button
            type="primary"
            className="mp-btn-ink"
            icon={<CloudDownloadOutlined />}
            onClick={() => void handleScrape(false)}
          >
            刮削 / 补抓
          </Button>
          <Button icon={<SyncOutlined />} onClick={() => void handleScrape(true)}>
            强制重抓
          </Button>
          <Button onClick={() => void handleReaggregate()} disabled={sources.length === 0}>
            离线重聚合
          </Button>
          <Button icon={<LockOutlined />} onClick={() => void setAllLocks(true)}>
            全锁
          </Button>
          <Button icon={<UnlockOutlined />} onClick={() => void setAllLocks(false)}>
            全解
          </Button>
          <Popconfirm
            title={`确定删除 ${item.number}？`}
            description="仅删除元数据条目，关联的本地视频索引会解除绑定，磁盘文件不受影响。"
            onConfirm={() => void handleDelete()}
          >
            <Button danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      </div>

      <Row gutter={[24, 24]}>
        <Col xs={24} lg={8}>
          <Card>
            <Space direction="vertical" size="middle" style={{ width: "100%" }}>
              {coverSrc ? (
                <Image
                  src={coverSrc}
                  alt={item.number}
                  style={{ width: "100%", borderRadius: 10, objectFit: "cover" }}
                />
              ) : (
                <div
                  className="mp-poster-placeholder"
                  style={{ height: 240, borderRadius: 10 }}
                >
                  <span className="mp-mono" style={{ fontSize: 20, fontWeight: 600 }}>
                    {item.number}
                  </span>
                  <span style={{ fontSize: 12, color: "var(--mp-ink-3)" }}>
                    暂无本地封面
                  </span>
                </div>
              )}

              {posterSrc && posterSrc !== coverSrc && (
                <div>
                  <Typography.Text
                    style={{
                      display: "block",
                      marginBottom: 8,
                      fontSize: 12,
                      color: "var(--mp-ink-3)",
                    }}
                  >
                    竖版海报
                  </Typography.Text>
                  <Image
                    src={posterSrc}
                    alt={`${item.number} poster`}
                    style={{ maxHeight: 280, borderRadius: 10 }}
                  />
                </div>
              )}

              {Object.keys(detail.scores ?? {}).length > 0 && (
                <div
                  style={{
                    display: "grid",
                    gridTemplateColumns: "repeat(2, minmax(0, 1fr))",
                    gap: 10,
                    paddingTop: 8,
                    borderTop: "1px solid var(--mp-border)",
                  }}
                >
                  {Object.entries(detail.scores ?? {}).map(([site, score]) => (
                    <div
                      key={site}
                      style={{
                        background: "var(--mp-subtle)",
                        borderRadius: 10,
                        padding: "10px 14px",
                      }}
                    >
                      <div className="mp-stat-label" style={{ marginBottom: 2 }}>
                        {site.toUpperCase()}
                      </div>
                      <div className="mp-serif" style={{ fontSize: 22, fontWeight: 500 }}>
                        {score ?? 0}{" "}
                        <span style={{ fontSize: 12, color: "var(--mp-ink-3)" }}>/ 10</span>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </Space>
          </Card>
        </Col>

        <Col xs={24} lg={16}>
          <Card>
            <Tabs
              items={[
                {
                  key: "edit",
                  label: "元数据与字段锁",
                  children: (
                    <Form
                      form={form}
                      layout="vertical"
                      onFinish={(vals) => void handleSave(vals)}
                    >
                      <Form.Item label={renderFieldLabel("标题", "title")} name="title">
                        <Input />
                      </Form.Item>
                      <Form.Item
                        label={renderFieldLabel("原标题", "original_title")}
                        name="originalTitle"
                      >
                        <Input />
                      </Form.Item>
                      <Row gutter={16}>
                        <Col xs={24} sm={12}>
                          <Form.Item
                            label={renderFieldLabel("发行日期", "release_date")}
                            name="releaseDate"
                          >
                            <Input placeholder="YYYY-MM-DD" className="mp-mono" />
                          </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                          <Form.Item
                            label={renderFieldLabel("时长（分钟）", "runtime")}
                            name="runtime"
                          >
                            <InputNumber min={0} style={{ width: "100%" }} />
                          </Form.Item>
                        </Col>
                      </Row>
                      <Row gutter={16}>
                        <Col xs={24} sm={12}>
                          <Form.Item label={renderFieldLabel("制作商", "studio")} name="studio">
                            <Input />
                          </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                          <Form.Item
                            label={renderFieldLabel("发行商", "publisher")}
                            name="publisher"
                          >
                            <Input />
                          </Form.Item>
                        </Col>
                      </Row>
                      <Row gutter={16}>
                        <Col xs={24} sm={12}>
                          <Form.Item label={renderFieldLabel("系列", "series")} name="series">
                            <Input />
                          </Form.Item>
                        </Col>
                        <Col xs={24} sm={12}>
                          <Form.Item label={renderFieldLabel("导演", "director")} name="director">
                            <Input />
                          </Form.Item>
                        </Col>
                      </Row>
                      <Form.Item label={renderFieldLabel("演员", "actors")} name="actors">
                        <Select mode="tags" tokenSeparators={[","]} placeholder="输入后回车添加" />
                      </Form.Item>
                      <Form.Item label={renderFieldLabel("标签", "tags")} name="tags">
                        <Select mode="tags" tokenSeparators={[","]} placeholder="输入后回车添加" />
                      </Form.Item>
                      <Form.Item label={renderFieldLabel("简介", "plot")} name="plot">
                        <Input.TextArea rows={4} />
                      </Form.Item>
                      <Form.Item style={{ marginBottom: 0 }}>
                        <Button
                          type="primary"
                          className="mp-btn-ink"
                          htmlType="submit"
                          icon={<SaveOutlined />}
                          loading={saving}
                        >
                          保存修改（自动锁定变更字段）
                        </Button>
                      </Form.Item>
                    </Form>
                  ),
                },
                {
                  key: "compare",
                  label: `多源对比 (${sources.length})`,
                  children:
                    sources.length === 0 ? (
                      <Empty description="暂无多源快照，点击上方「刮削 / 补抓」获取站点数据" />
                    ) : (
                      <Table
                        rowKey="key"
                        size="small"
                        columns={compareColumns}
                        dataSource={compareFields}
                        pagination={false}
                        scroll={{ x: true }}
                      />
                    ),
                },
                {
                  key: "stills",
                  label: `本地剧照 (${allLocalStills.length})`,
                  children:
                    allLocalStills.length === 0 ? (
                      <Empty description="尚未下载本地剧照（可在设置中勾选下载 extrafanart 后重新刮削）" />
                    ) : (
                      <Image.PreviewGroup>
                        <Row gutter={[12, 12]}>
                          {allLocalStills.map((url) => (
                            <Col xs={12} sm={8} md={6} key={url}>
                              <Image
                                src={url}
                                style={{
                                  width: "100%",
                                  height: 110,
                                  objectFit: "cover",
                                  borderRadius: 8,
                                }}
                              />
                            </Col>
                          ))}
                        </Row>
                      </Image.PreviewGroup>
                    ),
                },
              ]}
            />
          </Card>
        </Col>
      </Row>
    </div>
  );
}
