import type { ReactNode } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { Button, Layout, Space, Tooltip } from "antd";
import {
  AppstoreOutlined,
  FolderOpenOutlined,
  MoonOutlined,
  SettingOutlined,
  SunOutlined,
  UnorderedListOutlined,
} from "@ant-design/icons";
import type { AppInfo } from "../../bindings/magpie/internal/app";

const { Header, Content } = Layout;

interface AppLayoutProps {
  darkMode: boolean;
  onToggleDarkMode: (dark: boolean) => void;
  appInfo: AppInfo | null;
  children: ReactNode;
}

const navItems = [
  { key: "/", icon: <AppstoreOutlined />, label: "片库" },
  { key: "/libraries", icon: <FolderOpenOutlined />, label: "媒体库" },
  { key: "/tasks", icon: <UnorderedListOutlined />, label: "任务" },
  { key: "/settings", icon: <SettingOutlined />, label: "设置" },
];

export default function AppLayout({
  darkMode,
  onToggleDarkMode,
  appInfo,
  children,
}: AppLayoutProps) {
  const location = useLocation();
  const navigate = useNavigate();

  const currentKey = navItems.some((i) => i.key === location.pathname)
    ? location.pathname
    : "/";

  return (
    <Layout style={{ minHeight: "100vh", background: "var(--mp-bg)" }}>
      <Header
        style={{
          position: "sticky",
          top: 0,
          zIndex: 100,
          height: 64,
          lineHeight: "64px",
          padding: "0 32px",
          background: darkMode ? "rgba(20, 20, 19, 0.88)" : "rgba(250, 249, 245, 0.88)",
          backdropFilter: "blur(12px)",
          borderBottom: "1px solid var(--mp-border)",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        {/* Left: Editorial Brand Mark + Top Nav */}
        <div style={{ display: "flex", alignItems: "center", gap: 36 }}>
          <div
            onClick={() => navigate("/")}
            style={{
              display: "flex",
              alignItems: "center",
              gap: 10,
              cursor: "pointer",
              userSelect: "none",
            }}
          >
            <img
              src="/magpie-icon.png"
              alt="Magpie"
              style={{
                width: 28,
                height: 28,
                borderRadius: 7,
                border: "1px solid var(--mp-border)",
                objectFit: "cover",
                display: "block",
              }}
            />
            <span
              className="mp-serif"
              style={{
                fontSize: 19,
                fontWeight: 600,
                color: "var(--mp-ink)",
                letterSpacing: "0.02em",
              }}
            >
              MAGPIE
            </span>
          </div>

          <nav style={{ display: "flex", alignItems: "center", gap: 6 }}>
            {navItems.map((item) => {
              const active = currentKey === item.key;
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => navigate(item.key)}
                  style={{
                    display: "inline-flex",
                    alignItems: "center",
                    gap: 7,
                    height: 36,
                    padding: "0 14px",
                    borderRadius: 999,
                    border: active ? "1px solid var(--mp-border-strong)" : "1px solid transparent",
                    background: active ? "var(--mp-surface)" : "transparent",
                    color: active ? "var(--mp-ink)" : "var(--mp-ink-2)",
                    fontSize: 14,
                    fontWeight: active ? 500 : 400,
                    cursor: "pointer",
                    transition: "all 0.18s ease",
                  }}
                >
                  <span style={{ fontSize: 14, color: active ? "var(--mp-accent)" : "inherit" }}>
                    {item.icon}
                  </span>
                  <span>{item.label}</span>
                </button>
              );
            })}
          </nav>
        </div>

        {/* Right: Version pill + Theme toggle */}
        <Space size={10}>
          {appInfo && (
            <span className="mp-pill-tag mp-mono">v{appInfo.version}</span>
          )}
          <Tooltip title={darkMode ? "切换浅色纸面" : "切换深色炭黑"}>
            <Button
              type="text"
              shape="circle"
              icon={darkMode ? <SunOutlined /> : <MoonOutlined />}
              onClick={() => onToggleDarkMode(!darkMode)}
              style={{ color: "var(--mp-ink-2)" }}
            />
          </Tooltip>
        </Space>
      </Header>

      <Content
        style={{
          padding: "32px 32px 48px 32px",
          background: "var(--mp-bg)",
        }}
      >
        <div className="mp-page-shell">{children}</div>
      </Content>
    </Layout>
  );
}
