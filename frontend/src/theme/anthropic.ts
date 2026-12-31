import { theme as antdTheme, type ThemeConfig } from "antd";

export interface MagpiePalette {
  bgCanvas: string;
  bgElevated: string;
  bgSubtle: string;
  border: string;
  borderStrong: string;
  inkPrimary: string;
  inkSecondary: string;
  inkMuted: string;
  accent: string;
  accentHover: string;
  accentSoft: string;
  buttonDarkBg: string;
  buttonDarkText: string;
}

export const LIGHT_PALETTE: MagpiePalette = {
  bgCanvas: "#FAF9F5",
  bgElevated: "#FFFFFF",
  bgSubtle: "#F2EFE7",
  border: "#E6E2D8",
  borderStrong: "#D6D1C4",
  inkPrimary: "#141413",
  inkSecondary: "#5E5D59",
  inkMuted: "#87857E",
  accent: "#D97757",
  accentHover: "#C46546",
  accentSoft: "rgba(217, 119, 87, 0.12)",
  buttonDarkBg: "#141413",
  buttonDarkText: "#FAF9F5",
};

export const DARK_PALETTE: MagpiePalette = {
  bgCanvas: "#141413",
  bgElevated: "#1C1B19",
  bgSubtle: "#252420",
  border: "#2E2C27",
  borderStrong: "#3D3A34",
  inkPrimary: "#F4F3EE",
  inkSecondary: "#B0AEA6",
  inkMuted: "#7E7C75",
  accent: "#D97757",
  accentHover: "#E28B6E",
  accentSoft: "rgba(217, 119, 87, 0.16)",
  buttonDarkBg: "#F4F3EE",
  buttonDarkText: "#141413",
};

export function getPalette(darkMode: boolean): MagpiePalette {
  return darkMode ? DARK_PALETTE : LIGHT_PALETTE;
}

export function buildAnthropicTheme(darkMode: boolean): ThemeConfig {
  const p = getPalette(darkMode);
  return {
    algorithm: darkMode ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
    token: {
      colorPrimary: p.accent,
      colorInfo: p.accent,
      colorLink: p.accent,
      colorLinkHover: p.accentHover,
      colorBgBase: p.bgCanvas,
      colorBgLayout: p.bgCanvas,
      colorBgContainer: p.bgElevated,
      colorBgElevated: p.bgElevated,
      colorBorder: p.border,
      colorBorderSecondary: p.border,
      colorTextBase: p.inkPrimary,
      colorText: p.inkPrimary,
      colorTextSecondary: p.inkSecondary,
      colorTextTertiary: p.inkMuted,
      borderRadius: 10,
      borderRadiusLG: 14,
      borderRadiusSM: 6,
      controlHeight: 38,
      fontFamily:
        '"Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
      boxShadow: "0 1px 2px rgba(20, 20, 19, 0.04)",
      boxShadowSecondary: "0 6px 20px rgba(20, 20, 19, 0.06)",
    },
    components: {
      Layout: {
        bodyBg: p.bgCanvas,
        headerBg: p.bgCanvas,
        siderBg: p.bgSubtle,
      },
      Menu: {
        itemBg: "transparent",
        itemSelectedBg: darkMode ? "#2A2823" : "#EAE6DC",
        itemSelectedColor: p.inkPrimary,
        itemHoverBg: darkMode ? "rgba(255,255,255,0.05)" : "rgba(20,20,19,0.04)",
        itemColor: p.inkSecondary,
        itemBorderRadius: 10,
        itemHeight: 40,
      },
      Button: {
        primaryColor: "#FFFFFF",
        defaultBg: p.bgElevated,
        defaultBorderColor: p.borderStrong,
        defaultColor: p.inkPrimary,
        borderRadius: 999,
        paddingInline: 18,
      },
      Card: {
        colorBgContainer: p.bgElevated,
        colorBorderSecondary: p.border,
        borderRadiusLG: 14,
      },
      Table: {
        headerBg: p.bgSubtle,
        headerColor: p.inkSecondary,
        borderColor: p.border,
        rowHoverBg: darkMode ? "#22211D" : "#F7F5EE",
      },
      Input: {
        activeBorderColor: p.inkPrimary,
        hoverBorderColor: p.borderStrong,
        colorBgContainer: p.bgElevated,
      },
      Select: {
        colorBgContainer: p.bgElevated,
      },
      Tabs: {
        inkBarColor: p.accent,
        itemActiveColor: p.inkPrimary,
        itemSelectedColor: p.inkPrimary,
        itemColor: p.inkSecondary,
      },
      Tag: {
        borderRadiusSM: 999,
      },
    },
  };
}
