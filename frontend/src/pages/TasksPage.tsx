import { useCallback, useEffect, useState } from "react";
import { App as AntdApp, Button, Card, Progress, Space, Table, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import { ClearOutlined, ReloadOutlined } from "@ant-design/icons";
import { Events } from "@wailsio/runtime";
import { TaskUpdated } from "../../bindings/events";
import { TaskService, type TaskItem } from "../../bindings/magpie/internal/app";

const statusColors: Record<string, string> = {
  pending: "default",
  running: "processing",
  succeeded: "success",
  failed: "error",
  cancelled: "warning",
};

export default function TasksPage() {
  const { message } = AntdApp.useApp();
  const [tasks, setTasks] = useState<TaskItem[]>([]);
  const [loading, setLoading] = useState(false);

  const loadTasks = useCallback(async () => {
    setLoading(true);
    try {
      const list = await TaskService.List(100);
      setTasks(list ?? []);
    } catch (err) {
      message.error(`加载任务列表失败: ${String(err)}`);
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void loadTasks();
  }, [loadTasks]);

  useEffect(() => {
    const off = Events.On(TaskUpdated, (event: { data?: unknown }) => {
      const raw = Array.isArray(event.data) ? event.data[0] : event.data;
      const updated = raw as TaskItem | undefined;
      if (!updated || typeof updated.id !== "number") {
        void loadTasks();
        return;
      }
      setTasks((prev) => {
        const idx = prev.findIndex((t) => t.id === updated.id);
        if (idx >= 0) {
          const next = [...prev];
          next[idx] = updated;
          return next;
        }
        return [updated, ...prev];
      });
    });
    return () => {
      off();
    };
  }, [loadTasks]);

  const handleClearCompleted = async () => {
    try {
      await TaskService.ClearCompleted();
      message.success("已清理已完成/失败的任务记录");
      await loadTasks();
    } catch (err) {
      message.error(`清理失败: ${String(err)}`);
    }
  };

  const columns: ColumnsType<TaskItem> = [
    { title: "ID", dataIndex: "id", key: "id", width: 70 },
    { title: "类型", dataIndex: "kind", key: "kind", width: 100 },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 110,
      render: (status: string) => (
        <Tag color={statusColors[status] ?? "default"}>{status}</Tag>
      ),
    },
    {
      title: "进度",
      dataIndex: "progress",
      key: "progress",
      width: 150,
      render: (progress: number, record) => (
        <Progress
          percent={progress}
          size="small"
          status={record.status === "failed" ? "exception" : undefined}
        />
      ),
    },
    { title: "消息", dataIndex: "message", key: "message" },
    {
      title: "错误信息",
      dataIndex: "error",
      key: "error",
      width: 240,
      render: (err: string) =>
        err ? (
          <Tooltip title={err}>
            <Typography.Text type="danger" ellipsis style={{ maxWidth: 220 }}>
              {err}
            </Typography.Text>
          </Tooltip>
        ) : (
          "-"
        ),
    },
    { title: "更新时间", dataIndex: "updatedAt", key: "updatedAt", width: 200 },
  ];

  return (
    <div>
      <div className="mp-editorial-header">
        <div>
          <h1 className="mp-editorial-title">任务队列</h1>
          <p className="mp-editorial-subtitle">
            实时查看多源刮削、目录扫描与整理落盘的后台执行状态
          </p>
        </div>
        <Space size={10}>
          <Button icon={<ClearOutlined />} onClick={() => void handleClearCompleted()}>
            清理已完成
          </Button>
          <Button
            type="primary"
            className="mp-btn-ink"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => void loadTasks()}
          >
            刷新
          </Button>
        </Space>
      </div>

      <Card>
        <Table
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={tasks}
          pagination={false}
        />
      </Card>
    </div>
  );
}
