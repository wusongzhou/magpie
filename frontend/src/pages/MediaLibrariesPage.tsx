import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  App as AntdApp,
  Button,
  Card,
  Checkbox,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
  FolderOpenOutlined,
  LinkOutlined,
  PlusOutlined,
  ReloadOutlined,
  ScanOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { Events } from "@wailsio/runtime";
import { LibraryUpdated, MetadataUpdated } from "../../bindings/events";
import {
  LibraryService,
  type CreateLibraryRequest,
  type LibraryItem,
  type MediaFileItem,
  type UpdateLibraryRequest,
} from "../../bindings/magpie/internal/app";

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "-";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let val = bytes;
  let i = 0;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

const fileStatusTag: Record<string, { color: string; label: string }> = {
  pending: { color: "default", label: "待关联" },
  linked: { color: "blue", label: "已关联" },
  organized: { color: "green", label: "已整理" },
};

export default function MediaLibrariesPage() {
  const { message, modal } = AntdApp.useApp();
  const navigate = useNavigate();

  const [libraries, setLibraries] = useState<LibraryItem[]>([]);
  const [libLoading, setLibLoading] = useState(false);

  const [files, setFiles] = useState<MediaFileItem[]>([]);
  const [filesTotal, setFilesTotal] = useState(0);
  const [fileLoading, setFileLoading] = useState(false);
  const [filterLibId, setFilterLibId] = useState<number>(0);
  const [filterStatus, setFilterStatus] = useState<string>("");
  const [filterKeyword, setFilterKeyword] = useState<string>("");
  const [selectedRowKeys, setSelectedRowKeys] = useState<number[]>([]);

  const [createOpen, setCreateOpen] = useState(false);
  const [editingLib, setEditingLib] = useState<LibraryItem | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [createForm] = Form.useForm<CreateLibraryRequest>();
  const [editForm] = Form.useForm<UpdateLibraryRequest>();

  const [bindTarget, setBindTarget] = useState<MediaFileItem | null>(null);
  const [bindNumber, setBindNumber] = useState("");
  const [bindScrapeIfMissing, setBindScrapeIfMissing] = useState(true);
  const [bindSubmitting, setBindSubmitting] = useState(false);

  const loadLibraries = useCallback(async () => {
    setLibLoading(true);
    try {
      const list = await LibraryService.List();
      setLibraries(list ?? []);
    } catch (err) {
      message.error(`加载媒体库失败: ${String(err)}`);
    } finally {
      setLibLoading(false);
    }
  }, [message]);

  const loadFiles = useCallback(async () => {
    setFileLoading(true);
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
      message.error(`加载本地文件失败: ${String(err)}`);
    } finally {
      setFileLoading(false);
    }
  }, [filterLibId, filterStatus, filterKeyword, message]);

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

  const handleCreate = async () => {
    try {
      const values = await createForm.validateFields();
      setSubmitting(true);
      await LibraryService.Create({
        ...values,
        minFileSize: (values.minFileSize || 0) * 1024 * 1024,
      });
      message.success("媒体库创建成功");
      setCreateOpen(false);
      createForm.resetFields();
      await loadLibraries();
    } catch (err) {
      if (err && typeof err === "object" && "errorFields" in err) return;
      message.error(`创建失败: ${String(err)}`);
    } finally {
      setSubmitting(false);
    }
  };

  const openEditModal = (lib: LibraryItem) => {
    setEditingLib(lib);
    editForm.setFieldsValue({
      name: lib.name,
      automation: lib.automation,
      autoOrganize: lib.autoOrganize,
      moveMode: lib.moveMode,
      videoTemplate: lib.videoTemplate,
      writeNfo: lib.writeNfo,
      copyResources: lib.copyResources ?? ["poster", "thumb"],
      minFileSize: Math.round((lib.minFileSize || 0) / (1024 * 1024)),
    });
  };

  const handleUpdate = async () => {
    if (!editingLib) return;
    try {
      const values = await editForm.validateFields();
      setSubmitting(true);
      await LibraryService.Update(editingLib.id, {
        ...values,
        minFileSize: (values.minFileSize || 0) * 1024 * 1024,
      });
      message.success("媒体库配置已更新");
      setEditingLib(null);
      await loadLibraries();
    } catch (err) {
      if (err && typeof err === "object" && "errorFields" in err) return;
      message.error(`更新失败: ${String(err)}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleScan = async (lib: LibraryItem) => {
    try {
      await LibraryService.ScanLibrary(lib.id);
      message.success(`已提交扫描任务：${lib.name}`);
    } catch (err) {
      message.error(`触发扫描失败: ${String(err)}`);
    }
  };

  const handleDelete = async (item: LibraryItem) => {
    try {
      await LibraryService.Delete(item.id);
      message.success(`已移除媒体库 ${item.name}`);
      await loadLibraries();
      await loadFiles();
    } catch (err) {
      message.error(`删除失败: ${String(err)}`);
    }
  };

  const openBindModal = (file: MediaFileItem) => {
    setBindTarget(file);
    setBindNumber(file.extractedNumber || "");
    setBindScrapeIfMissing(true);
  };

  const handleBind = async () => {
    if (!bindTarget || !bindNumber.trim()) {
      message.warning("请输入番号");
      return;
    }
    setBindSubmitting(true);
    try {
      await LibraryService.BindMediaFile(
        bindTarget.id,
        bindNumber.trim(),
        bindScrapeIfMissing,
      );
      message.success(`已指认番号 ${bindNumber.trim()}`);
      setBindTarget(null);
      await loadFiles();
    } catch (err) {
      message.error(`指认失败: ${String(err)}`);
    } finally {
      setBindSubmitting(false);
    }
  };

  const handlePreviewPath = async (file: MediaFileItem) => {
    try {
      const target = await LibraryService.PreviewOrganizePath(file.id);
      modal.info({
        title: `整理路径预览 · ${file.metadataNumber || file.fileName}`,
        content: (
          <Space direction="vertical" size="small" style={{ width: "100%" }}>
            <Typography.Text type="secondary">当前路径：</Typography.Text>
            <Typography.Text code>{file.path}</Typography.Text>
            <Typography.Text type="secondary">目标路径：</Typography.Text>
            <Typography.Text code>{target}</Typography.Text>
          </Space>
        ),
        width: 640,
      });
    } catch (err) {
      message.error(`无法预览: ${String(err)}`);
    }
  };

  const handleOrganizeSelected = async (ids: number[]) => {
    if (ids.length === 0) {
      message.warning("请先选择至少一个已关联元数据的视频文件");
      return;
    }
    try {
      await LibraryService.OrganizeFiles(ids);
      message.success(`已提交整理任务（共 ${ids.length} 个文件）`);
      setSelectedRowKeys([]);
    } catch (err) {
      message.error(`提交整理任务失败: ${String(err)}`);
    }
  };

  const libColumns: ColumnsType<LibraryItem> = [
    { title: "名称", dataIndex: "name", key: "name" },
    { title: "根目录", dataIndex: "rootPath", key: "rootPath" },
    {
      title: "监控自动化",
      dataIndex: "automation",
      key: "automation",
      render: (val: string) => <Tag color="blue">{val}</Tag>,
    },
    {
      title: "整理方式",
      dataIndex: "moveMode",
      key: "moveMode",
      render: (val: string) => <Tag>{val}</Tag>,
    },
    {
      title: "自动整理",
      dataIndex: "autoOrganize",
      key: "autoOrganize",
      render: (val: boolean) => (val ? <Tag color="green">开启</Tag> : <Tag>关闭</Tag>),
    },
    { title: "文件数", dataIndex: "fileCount", key: "fileCount" },
    {
      title: "操作",
      key: "actions",
      render: (_, record) => (
        <Space size="small">
          <Button
            type="link"
            size="small"
            icon={<ScanOutlined />}
            onClick={() => void handleScan(record)}
          >
            扫描
          </Button>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEditModal(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title={`确定移除媒体库「${record.name}」？`}
            description="仅删除数据库索引，不会删除磁盘上的视频文件。"
            onConfirm={() => void handleDelete(record)}
          >
            <Button type="link" size="small" danger icon={<DeleteOutlined />}>
              移除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const fileColumns: ColumnsType<MediaFileItem> = [
    {
      title: "文件名",
      dataIndex: "fileName",
      key: "fileName",
      render: (name: string, record) => (
        <Tooltip title={record.path}>
          <Typography.Text ellipsis style={{ maxWidth: 260 }}>
            {name}
          </Typography.Text>
        </Tooltip>
      ),
    },
    { title: "媒体库", dataIndex: "libraryName", key: "libraryName", width: 120 },
    {
      title: "大小",
      dataIndex: "fileSize",
      key: "fileSize",
      width: 90,
      render: (sz: number) => formatBytes(sz),
    },
    {
      title: "文件标记",
      key: "phase",
      width: 180,
      render: (_, record) => (
        <Space size={4} wrap>
          {record.definition && <Tag color="blue">{record.definition.toUpperCase()}</Tag>}
          {record.hasSub && <Tag color="red">中字</Tag>}
          {record.mosaic === "cracked" && <Tag color="purple">破解</Tag>}
          {record.mosaic === "leaked" && <Tag color="orange">流出</Tag>}
          {record.mosaic === "uncensored" && <Tag color="gold">无码</Tag>}
        </Space>
      ),
    },
    {
      title: "关联元数据",
      key: "metadata",
      width: 150,
      render: (_, record) =>
        record.metadataId ? (
          <Button
            type="link"
            style={{ padding: 0 }}
            onClick={() => navigate(`/metadata/${record.metadataId}`)}
          >
            {record.metadataNumber || `#${record.metadataId}`}
          </Button>
        ) : (
          <Typography.Text type="secondary">
            未关联{record.extractedNumber ? ` (${record.extractedNumber})` : ""}
          </Typography.Text>
        ),
    },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 90,
      render: (st: string) => {
        const info = fileStatusTag[st] ?? { color: "default", label: st };
        return <Tag color={info.color}>{info.label}</Tag>;
      },
    },
    {
      title: "操作",
      key: "actions",
      width: 220,
      render: (_, record) => (
        <Space size="small">
          <Button
            type="link"
            size="small"
            icon={<LinkOutlined />}
            onClick={() => openBindModal(record)}
          >
            指认番号
          </Button>
          {record.metadataId && (
            <>
              <Button
                type="link"
                size="small"
                icon={<EyeOutlined />}
                onClick={() => void handlePreviewPath(record)}
              >
                预览
              </Button>
              <Button
                type="link"
                size="small"
                icon={<FolderOpenOutlined />}
                onClick={() => void handleOrganizeSelected([record.id])}
              >
                整理
              </Button>
            </>
          )}
        </Space>
      ),
    },
  ];

  return (
    <div>
      <div className="mp-editorial-header">
        <div>
          <h1 className="mp-editorial-title">媒体库与本地文件</h1>
          <p className="mp-editorial-subtitle">
            监控下载目录、自动按番号关联已有档案，并按模板整理落盘给 Emby / Jellyfin
          </p>
        </div>
        <Space size={10}>
          <Button
            icon={<ReloadOutlined />}
            loading={libLoading || fileLoading}
            onClick={() => {
              void loadLibraries();
              void loadFiles();
            }}
          >
            刷新
          </Button>
          <Button
            type="primary"
            className="mp-btn-ink"
            icon={<PlusOutlined />}
            onClick={() => setCreateOpen(true)}
          >
            添加媒体库
          </Button>
        </Space>
      </div>

      <Card>
      <Tabs
        items={[
          {
            key: "libraries",
            label: `媒体库管理 (${libraries.length})`,
            children: (
              <Table
                rowKey="id"
                loading={libLoading}
                columns={libColumns}
                dataSource={libraries}
                pagination={false}
              />
            ),
          },
          {
            key: "files",
            label: `本地视频文件 (${filesTotal})`,
            children: (
              <Space direction="vertical" size="middle" style={{ width: "100%" }}>
                <Space wrap style={{ width: "100%", justifyContent: "space-between" }}>
                  <Space wrap>
                    <Select
                      style={{ width: 160 }}
                      value={filterLibId}
                      onChange={setFilterLibId}
                      options={[
                        { value: 0, label: "全部媒体库" },
                        ...libraries.map((l) => ({ value: l.id, label: l.name })),
                      ]}
                    />
                    <Select
                      style={{ width: 130 }}
                      value={filterStatus}
                      onChange={setFilterStatus}
                      options={[
                        { value: "", label: "全部状态" },
                        { value: "pending", label: "待关联" },
                        { value: "linked", label: "已关联" },
                        { value: "organized", label: "已整理" },
                      ]}
                    />
                    <Input.Search
                      placeholder="按文件名或路径筛选"
                      allowClear
                      value={filterKeyword}
                      onChange={(e) => setFilterKeyword(e.target.value)}
                      onSearch={() => void loadFiles()}
                      enterButton={<SearchOutlined />}
                      style={{ width: 240 }}
                    />
                  </Space>
                  <Space>
                    <Button
                      icon={<ReloadOutlined />}
                      loading={fileLoading}
                      onClick={() => void loadFiles()}
                    >
                      刷新
                    </Button>
                    <Button
                      type="primary"
                      className="mp-btn-ink"
                      icon={<FolderOpenOutlined />}
                      disabled={selectedRowKeys.length === 0}
                      onClick={() => void handleOrganizeSelected(selectedRowKeys)}
                    >
                      批量整理落盘 ({selectedRowKeys.length})
                    </Button>
                  </Space>
                </Space>

                <Table
                  rowKey="id"
                  size="small"
                  loading={fileLoading}
                  columns={fileColumns}
                  dataSource={files}
                  rowSelection={{
                    selectedRowKeys,
                    onChange: (keys) => setSelectedRowKeys(keys.map(Number)),
                    getCheckboxProps: (record) => ({
                      disabled: !record.metadataId,
                    }),
                  }}
                  pagination={false}
                />
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title="添加媒体库"
        open={createOpen}
        onOk={() => void handleCreate()}
        onCancel={() => setCreateOpen(false)}
        confirmLoading={submitting}
        destroyOnClose
      >
        <Form
          form={createForm}
          layout="vertical"
          initialValues={{
            automation: "scrape",
            autoOrganize: false,
            moveMode: "move",
            videoTemplate: "{studio}/{number}/{number}[-CD{cd?}][-{sub?}]",
            writeNfo: true,
            copyResources: ["poster", "thumb"],
            minFileSize: 0,
          }}
        >
          <Form.Item label="名称" name="name">
            <Input placeholder="留空则默认使用目录名" />
          </Form.Item>
          <Form.Item
            label="目录路径"
            name="rootPath"
            rules={[{ required: true, message: "请输入本地目录路径" }]}
          >
            <Input placeholder="例如：D:\Media\Downloads" />
          </Form.Item>
          <Form.Item label="监控自动化级别" name="automation">
            <Select
              options={[
                { value: "none", label: "关闭监控" },
                { value: "watch", label: "仅监控入库与自动关联" },
                { value: "scrape", label: "监控入库 + 未收录时自动刮削" },
              ]}
            />
          </Form.Item>
          <Form.Item label="整理方式" name="moveMode">
            <Select
              options={[
                { value: "move", label: "移动 (move)" },
                { value: "copy", label: "复制 (copy)" },
                { value: "hardlink", label: "硬链接 (hardlink)" },
                { value: "symlink", label: "软链接 (symlink)" },
                { value: "strm", label: "生成 STRM (strm)" },
              ]}
            />
          </Form.Item>
          <Form.Item label="视频路径模板" name="videoTemplate">
            <Input />
          </Form.Item>
          <Form.Item label="整理时复制资源" name="copyResources">
            <Select
              mode="multiple"
              options={[
                { value: "poster", label: "海报 (poster.jpg)" },
                { value: "thumb", label: "封面与背景图 (thumb.jpg / fanart.jpg)" },
                { value: "extrafanart", label: "剧照 (extrafanart/)" },
              ]}
            />
          </Form.Item>
          <Form.Item label="最小文件大小过滤（MB，0 表示不限制）" name="minFileSize">
            <InputNumber min={0} style={{ width: 160 }} />
          </Form.Item>
          <Space size="large">
            <Form.Item label="自动整理" name="autoOrganize" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item label="写出 NFO" name="writeNfo" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Space>
        </Form>
      </Modal>

      <Modal
        title={`编辑媒体库 · ${editingLib?.name ?? ""}`}
        open={editingLib !== null}
        onOk={() => void handleUpdate()}
        onCancel={() => setEditingLib(null)}
        confirmLoading={submitting}
        destroyOnClose
      >
        <Form form={editForm} layout="vertical">
          <Form.Item label="名称" name="name">
            <Input />
          </Form.Item>
          <Form.Item label="监控自动化级别" name="automation">
            <Select
              options={[
                { value: "none", label: "关闭监控" },
                { value: "watch", label: "仅监控入库与自动关联" },
                { value: "scrape", label: "监控入库 + 未收录时自动刮削" },
              ]}
            />
          </Form.Item>
          <Form.Item label="整理方式" name="moveMode">
            <Select
              options={[
                { value: "move", label: "移动 (move)" },
                { value: "copy", label: "复制 (copy)" },
                { value: "hardlink", label: "硬链接 (hardlink)" },
                { value: "symlink", label: "软链接 (symlink)" },
                { value: "strm", label: "生成 STRM (strm)" },
              ]}
            />
          </Form.Item>
          <Form.Item label="视频路径模板" name="videoTemplate">
            <Input />
          </Form.Item>
          <Form.Item label="整理时复制资源" name="copyResources">
            <Select
              mode="multiple"
              options={[
                { value: "poster", label: "海报 (poster.jpg)" },
                { value: "thumb", label: "封面与背景图 (thumb.jpg / fanart.jpg)" },
                { value: "extrafanart", label: "剧照 (extrafanart/)" },
              ]}
            />
          </Form.Item>
          <Form.Item label="最小文件大小过滤（MB，0 表示不限制）" name="minFileSize">
            <InputNumber min={0} style={{ width: 160 }} />
          </Form.Item>
          <Space size="large">
            <Form.Item label="自动整理" name="autoOrganize" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item label="写出 NFO" name="writeNfo" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Space>
        </Form>
      </Modal>

      <Modal
        title="手动指认番号"
        open={bindTarget !== null}
        onOk={() => void handleBind()}
        onCancel={() => setBindTarget(null)}
        confirmLoading={bindSubmitting}
        destroyOnClose
      >
        <Space direction="vertical" size="middle" style={{ width: "100%" }}>
          <Typography.Text type="secondary">
            文件：{bindTarget?.fileName}
          </Typography.Text>
          <Input
            placeholder="输入番号，例如 SSIS-001"
            value={bindNumber}
            onChange={(e) => setBindNumber(e.target.value)}
            onPressEnter={() => void handleBind()}
            autoFocus
          />
          <Checkbox
            checked={bindScrapeIfMissing}
            onChange={(e) => setBindScrapeIfMissing(e.target.checked)}
          >
            若片库中尚无该番号，自动创建并提交多源刮削
          </Checkbox>
        </Space>
      </Modal>
      </Card>
    </div>
  );
}
