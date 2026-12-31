import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { AnimatePresence, motion } from "motion/react";
import {
  Check,
  Copy,
  CornerDownLeft,
  Plug,
  PlugZap,
  RotateCcw,
  ShieldAlert,
  Square,
  Wrench,
} from "lucide-react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { AcpEvent } from "../../bindings/events";
import {
  AcpService,
  type ACPConfigOption,
  type ACPPreset,
  type ACPStatus,
} from "../../bindings/magpie/internal/app";
import type {
  Event as ACPEventPayload,
  PermissionOption,
} from "../../bindings/magpie/internal/core/acp";
import { MarkdownText } from "../components/MarkdownText";
import { Button } from "../components/ui/button";
import { Textarea } from "../components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";
import { SUBTLE_FADE } from "../lib/motion";
import { cn } from "../lib/utils";

interface ToolCallItem {
  id: string;
  title: string;
  status: string;
}

interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  text: string;
  thought?: string;
  tools?: ToolCallItem[];
  error?: string;
}

interface PendingPermission {
  requestId: string;
  title: string;
  options: PermissionOption[];
}

const STARTER_PROMPTS = [
  "统计当前片库概览",
  "列出最近失败的刮削任务",
  "按片商统计收录最多的前几家",
  "列出最近入库的 10 部影片",
];

// Keep conversation history alive while navigating between pages in the same session.
let cachedMessages: ChatMessage[] = [];
let cachedPermission: PendingPermission | null = null;

function toolStatusDotClass(status: string): string {
  const s = status.toLowerCase();
  if (s === "completed" || s === "done" || s === "succeeded") return "bg-emerald-600";
  if (s === "failed" || s === "error") return "bg-destructive";
  return "bg-accent animate-pulse";
}

export default function AssistantPage() {
  const navigate = useNavigate();
  const [status, setStatus] = useState<ACPStatus | null>(null);
  const [presets, setPresets] = useState<ACPPreset[]>([]);
  const [modelOption, setModelOption] = useState<ACPConfigOption | null>(null);
  const [switchingModel, setSwitchingModel] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [streaming, setStreaming] = useState(false);
  const [input, setInput] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>(() => cachedMessages);
  const [permission, setPermission] = useState<PendingPermission | null>(() => cachedPermission);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const bottomRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    cachedMessages = messages;
  }, [messages]);

  useEffect(() => {
    cachedPermission = permission;
  }, [permission]);

  const refreshModelOption = async (connected: boolean) => {
    if (!connected) {
      setModelOption(null);
      return;
    }
    try {
      const opts = (await AcpService.ListConfigOptions()) ?? [];
      setModelOption(opts.find((o) => o.category === "model" || o.id === "model") ?? null);
    } catch (err) {
      console.error("load acp config options:", err);
      setModelOption(null);
    }
  };

  const refreshStatus = async () => {
    try {
      const [st, list] = await Promise.all([AcpService.GetStatus(), AcpService.ListPresets()]);
      setStatus(st);
      setPresets(list ?? []);
      setStreaming(st.busy);
      await refreshModelOption(st.connected);
    } catch (err) {
      console.error("load acp status:", err);
    }
  };

  const handleModelChange = async (value: string) => {
    if (!modelOption) return;
    setSwitchingModel(true);
    try {
      const opts = (await AcpService.SetConfigOption(modelOption.id, value)) ?? [];
      const next = opts.find((o) => o.id === modelOption.id) ?? null;
      setModelOption(next);
      toast.success(`已切换模型：${next?.options?.find((v) => v.value === value)?.name ?? value}`);
    } catch (err) {
      toast.error(`切换模型失败: ${String(err)}`);
    } finally {
      setSwitchingModel(false);
    }
  };

  const handleCopyMessage = async (msg: ChatMessage) => {
    if (!msg.text) return;
    try {
      await navigator.clipboard.writeText(msg.text);
      setCopiedId(msg.id);
      window.setTimeout(() => setCopiedId((prev) => (prev === msg.id ? null : prev)), 1500);
    } catch {
      toast.error("复制失败");
    }
  };

  useEffect(() => {
    void refreshStatus();
  }, []);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, permission]);

  useEffect(() => {
    const off = Events.On(AcpEvent, (raw: { data?: unknown }) => {
      const ev = (Array.isArray(raw.data) ? raw.data[0] : raw.data) as ACPEventPayload | undefined;
      if (!ev || !ev.kind) return;

      switch (ev.kind) {
        case "chunk":
          setMessages((prev) => {
            if (prev.length === 0 || prev[prev.length - 1].role !== "assistant") {
              return [...prev, { id: `a-${Date.now()}`, role: "assistant", text: ev.text ?? "" }];
            }
            const next = [...prev];
            const last = { ...next[next.length - 1] };
            last.text += ev.text ?? "";
            next[next.length - 1] = last;
            return next;
          });
          break;

        case "thought":
          setMessages((prev) => {
            if (prev.length === 0 || prev[prev.length - 1].role !== "assistant") {
              return [
                ...prev,
                { id: `a-${Date.now()}`, role: "assistant", text: "", thought: ev.text ?? "" },
              ];
            }
            const next = [...prev];
            const last = { ...next[next.length - 1] };
            last.thought = (last.thought ?? "") + (ev.text ?? "");
            next[next.length - 1] = last;
            return next;
          });
          break;

        case "tool_call":
          setMessages((prev) => {
            const next = [...prev];
            if (next.length === 0 || next[next.length - 1].role !== "assistant") {
              next.push({ id: `a-${Date.now()}`, role: "assistant", text: "", tools: [] });
            }
            const last = { ...next[next.length - 1] };
            const tools = [...(last.tools ?? [])];
            const tid = ev.toolCallId || `tool-${tools.length}`;
            const idx = tools.findIndex((t) => t.id === tid);
            const item: ToolCallItem = {
              id: tid,
              title: ev.toolTitle || (idx >= 0 ? tools[idx].title : "工具调用"),
              status: ev.toolStatus || "running",
            };
            if (idx >= 0) tools[idx] = item;
            else tools.push(item);
            last.tools = tools;
            next[next.length - 1] = last;
            return next;
          });
          break;

        case "permission_request":
          setPermission({
            requestId: ev.requestId ?? "",
            title: ev.toolTitle || "操作确认",
            options: ev.options ?? [],
          });
          break;

        case "prompt_done":
          setStreaming(false);
          setPermission(null);
          void refreshStatus();
          break;

        case "error":
          setStreaming(false);
          setPermission(null);
          setMessages((prev) => {
            if (prev.length > 0 && prev[prev.length - 1].role === "assistant") {
              const next = [...prev];
              next[next.length - 1] = {
                ...next[next.length - 1],
                error: ev.text || "执行出错",
              };
              return next;
            }
            return [
              ...prev,
              { id: `e-${Date.now()}`, role: "assistant", text: "", error: ev.text || "执行出错" },
            ];
          });
          void refreshStatus();
          break;

        case "disconnected":
          setStreaming(false);
          setPermission(null);
          void refreshStatus();
          break;
      }
    });
    return () => {
      off();
    };
  }, []);

  const handleToggleConnect = async () => {
    setConnecting(true);
    try {
      if (status?.connected) {
        await AcpService.Disconnect();
        toast.success("已断开 ACP 会话");
      } else {
        const st = await AcpService.Connect();
        setStatus(st);
        toast.success(`已连接 ${st.command}`);
      }
      await refreshStatus();
    } catch (err) {
      toast.error(String(err));
    } finally {
      setConnecting(false);
    }
  };

  const handleReset = async () => {
    cachedMessages = [];
    cachedPermission = null;
    setMessages([]);
    setPermission(null);
    if (status?.connected) {
      try {
        await AcpService.Disconnect();
        await refreshStatus();
      } catch {
        // ignore
      }
    }
  };

  const handleSend = async (customText?: string) => {
    const text = (customText ?? input).trim();
    if (!text || streaming) return;
    if (!customText) setInput("");

    setMessages((prev) => [
      ...prev,
      { id: `u-${Date.now()}`, role: "user", text },
      { id: `a-${Date.now() + 1}`, role: "assistant", text: "" },
    ]);
    setStreaming(true);

    try {
      await AcpService.SendPrompt(text);
      await refreshStatus();
    } catch (err) {
      setStreaming(false);
      toast.error(String(err));
      setMessages((prev) => {
        const next = [...prev];
        if (next.length > 0 && next[next.length - 1].role === "assistant") {
          next[next.length - 1] = { ...next[next.length - 1], error: String(err) };
        }
        return next;
      });
    }
  };

  const handleCancel = async () => {
    try {
      await AcpService.CancelPrompt();
      setStreaming(false);
      setPermission(null);
    } catch (err) {
      toast.error(String(err));
    }
  };

  const handlePermission = async (optionId: string, cancelled: boolean) => {
    if (!permission) return;
    try {
      await AcpService.RespondPermission(permission.requestId, optionId, cancelled);
      setPermission(null);
    } catch (err) {
      toast.error(String(err));
    }
  };

  const activePresetName =
    presets.find((p) => p.id === status?.preset)?.name ?? status?.preset ?? "ACP";

  return (
    <div className="flex h-[calc(100dvh-10.5rem)] md:h-[calc(100dvh-10rem)] flex-col">
      {/* Header */}
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="flex flex-wrap items-baseline gap-3 sm:gap-4">
          <h1 className="font-serif text-3xl sm:text-4xl font-normal tracking-tight text-foreground">
            助理
          </h1>
          <button
            type="button"
            onClick={() => navigate("/settings")}
            title="前往设置调整 ACP 配置"
            className="inline-flex items-center gap-2 rounded-full border border-border px-3 py-1 text-xs text-muted-foreground transition-colors hover:border-border-strong hover:text-foreground cursor-pointer"
          >
            <span
              className={cn(
                "h-1.5 w-1.5 rounded-full",
                status?.connected
                  ? streaming
                    ? "bg-accent animate-pulse"
                    : "bg-emerald-600"
                  : "bg-muted-foreground/40",
              )}
            />
            <span>{activePresetName}</span>
            {status?.command && (
              <span className="font-mono text-[11px] opacity-65">{status.command}</span>
            )}
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {modelOption && (modelOption.options?.length ?? 0) > 0 && (
            <Select
              value={modelOption.currentValue}
              onValueChange={(v) => void handleModelChange(v)}
              disabled={switchingModel || streaming}
            >
              <SelectTrigger
                className="h-8 w-36 sm:w-44 rounded-full text-xs"
                title={modelOption.name}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {modelOption.options?.map((m) => (
                  <SelectItem key={m.value} value={m.value}>
                    {m.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          <Button
            variant="outline"
            size="sm"
            onClick={() => void handleReset()}
            disabled={streaming}
          >
            <RotateCcw className="h-3.5 w-3.5" />
            新会话
          </Button>
          <Button
            variant={status?.connected ? "outline" : "default"}
            size="sm"
            onClick={() => void handleToggleConnect()}
            disabled={connecting}
          >
            {status?.connected ? (
              <>
                <PlugZap className="h-3.5 w-3.5" />
                断开
              </>
            ) : (
              <>
                <Plug className="h-3.5 w-3.5" />
                {connecting ? "连接中..." : "连接"}
              </>
            )}
          </Button>
        </div>
      </div>

      {!status?.connected && status?.lastError && (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-md border border-destructive/30 bg-destructive/5 px-4 py-2 text-xs text-destructive">
          <span className="font-mono">{status.lastError}</span>
          <button
            type="button"
            onClick={() => navigate("/settings")}
            className="shrink-0 underline underline-offset-2 hover:opacity-80 cursor-pointer"
          >
            前往设置
          </button>
        </div>
      )}

      {/* Conversation Stream */}
      <div className="flex-1 overflow-y-auto py-8">
        {messages.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center text-center">
            <p className="font-serif text-2xl font-normal text-foreground">通过 ACP 驱动本地代理</p>
            <div className="mt-6 flex max-w-2xl flex-wrap justify-center gap-2">
              {STARTER_PROMPTS.map((prompt) => (
                <button
                  key={prompt}
                  type="button"
                  onClick={() => void handleSend(prompt)}
                  className="rounded-full border border-border px-4 py-1.5 text-xs text-muted-foreground transition-colors hover:border-foreground hover:text-foreground cursor-pointer"
                >
                  {prompt}
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="mx-auto max-w-3xl space-y-8">
            {messages.map((msg) => (
              <motion.article
                key={msg.id}
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={SUBTLE_FADE}
                className={cn(
                  "space-y-2.5",
                  msg.role === "user"
                    ? "border-l-2 border-accent pl-4"
                    : "border-b border-border/60 pb-7",
                )}
              >
                <div className="flex items-center justify-between gap-3">
                  <span className="font-mono text-[11px] uppercase tracking-wider text-muted-foreground">
                    {msg.role === "user" ? "你" : activePresetName}
                  </span>
                  {msg.role === "assistant" && msg.text && (
                    <button
                      type="button"
                      onClick={() => void handleCopyMessage(msg)}
                      className="inline-flex items-center gap-1 text-[11px] text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
                    >
                      {copiedId === msg.id ? (
                        <>
                          <Check className="h-3 w-3 text-emerald-700" />
                          <span>已复制</span>
                        </>
                      ) : (
                        <>
                          <Copy className="h-3 w-3" />
                          <span>复制</span>
                        </>
                      )}
                    </button>
                  )}
                </div>

                {msg.thought && (
                  <details className="text-xs text-muted-foreground">
                    <summary className="cursor-pointer select-none hover:text-foreground">
                      思考过程
                    </summary>
                    <pre className="mt-2 whitespace-pre-wrap font-mono text-[11px] leading-relaxed opacity-80">
                      {msg.thought}
                    </pre>
                  </details>
                )}

                {msg.tools && msg.tools.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {msg.tools.map((tool) => (
                      <span
                        key={tool.id}
                        className="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface/70 px-2.5 py-0.5 font-mono text-[11px] text-muted-foreground"
                      >
                        <span
                          className={cn(
                            "h-1.5 w-1.5 shrink-0 rounded-full",
                            toolStatusDotClass(tool.status),
                          )}
                        />
                        <Wrench className="h-3 w-3 text-accent" />
                        <span>{tool.title}</span>
                        <span className="opacity-60">· {tool.status}</span>
                      </span>
                    ))}
                  </div>
                )}

                {msg.text &&
                  (msg.role === "assistant" ? (
                    <MarkdownText content={msg.text} />
                  ) : (
                    <div className="whitespace-pre-wrap text-[14px] leading-7 text-foreground">
                      {msg.text}
                    </div>
                  ))}

                {msg.role === "assistant" && !msg.text && !msg.error && streaming && (
                  <span className="font-mono text-xs text-muted-foreground">正在思考...</span>
                )}

                {msg.error && <p className="font-mono text-xs text-destructive">{msg.error}</p>}
              </motion.article>
            ))}

            <AnimatePresence>
              {permission && (
                <motion.div
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, y: -4 }}
                  transition={SUBTLE_FADE}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-accent/50 bg-accent/5 px-4 py-3"
                >
                  <div className="flex items-center gap-2 text-xs text-foreground">
                    <ShieldAlert className="h-4 w-4 text-accent" />
                    <span>请求执行：</span>
                    <span className="font-mono font-medium">{permission.title}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    {permission.options.length > 0 ? (
                      permission.options.map((opt) => (
                        <Button
                          key={opt.optionId}
                          size="sm"
                          variant={opt.kind.startsWith("reject") ? "outline" : "default"}
                          onClick={() => void handlePermission(opt.optionId, false)}
                        >
                          {opt.name}
                        </Button>
                      ))
                    ) : (
                      <Button size="sm" onClick={() => void handlePermission("allow_once", false)}>
                        允许
                      </Button>
                    )}
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => void handlePermission("", true)}
                    >
                      拒绝
                    </Button>
                  </div>
                </motion.div>
              )}
            </AnimatePresence>

            <div ref={bottomRef} />
          </div>
        )}
      </div>

      {/* Prompt Composer */}
      <div className="border-t border-border pt-4">
        <div className="mx-auto max-w-3xl space-y-2">
          <div className="flex items-end gap-3">
            <Textarea
              rows={2}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing &&
                  e.keyCode !== 229
                ) {
                  e.preventDefault();
                  void handleSend();
                }
              }}
              placeholder="输入指令（Enter 发送，Shift+Enter 换行）..."
              className="min-h-[52px] resize-none"
            />
            {streaming ? (
              <Button variant="outline" onClick={() => void handleCancel()}>
                <Square className="h-3.5 w-3.5" />
                停止
              </Button>
            ) : (
              <Button onClick={() => void handleSend()} disabled={!input.trim()}>
                <CornerDownLeft className="h-3.5 w-3.5" />
                发送
              </Button>
            )}
          </div>
          {!status?.connected && (
            <div className="text-[11px] text-muted-foreground">
              发送消息时会自动连接 {activePresetName}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
