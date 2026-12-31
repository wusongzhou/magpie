import type { ReactNode } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { cn } from "../lib/utils";

interface AppLayoutProps {
  children: ReactNode;
}

const navItems = [
  { key: "/", label: "片库" },
  { key: "/actors", label: "演员" },
  { key: "/libraries", label: "媒体库" },
  { key: "/feeds", label: "订阅" },
  { key: "/tasks", label: "任务" },
  { key: "/assistant", label: "助理" },
  { key: "/logs", label: "日志" },
  { key: "/settings", label: "设置" },
];

export default function AppLayout({ children }: AppLayoutProps) {
  const location = useLocation();
  const navigate = useNavigate();

  const currentKey = navItems.some((i) => i.key === location.pathname)
    ? location.pathname
    : "/";

  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col">
      <header className="sticky top-0 z-40 h-16 border-b border-border bg-background/90 backdrop-blur-md">
        <div className="mx-auto flex h-full max-w-[1280px] items-center justify-between px-8 sm:px-12">
          <div className="flex items-center gap-12">
            <button
              type="button"
              onClick={() => navigate("/")}
              className="flex items-center gap-2.5 cursor-pointer select-none"
            >
              <img
                src="/magpie-icon.png"
                alt="Magpie"
                className="h-6 w-6 rounded-md border border-border object-cover"
              />
              <span className="font-serif text-[20px] font-medium tracking-tight text-foreground">
                Magpie
              </span>
            </button>

            <nav className="flex items-center gap-7 h-16">
              {navItems.map((item) => {
                const active = currentKey === item.key;
                return (
                  <button
                    key={item.key}
                    type="button"
                    onClick={() => navigate(item.key)}
                    className={cn(
                      "relative flex h-full items-center text-[14px] transition-colors cursor-pointer",
                      active
                        ? "font-medium text-foreground after:absolute after:bottom-[-1px] after:left-0 after:right-0 after:h-[1.5px] after:bg-accent"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {item.label}
                  </button>
                );
              })}
            </nav>
          </div>
        </div>
      </header>

      <main className="flex-1 px-8 py-10 sm:px-12 sm:py-12">
        <div className="mx-auto w-full max-w-[1280px]">{children}</div>
      </main>
    </div>
  );
}
