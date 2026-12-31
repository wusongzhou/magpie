import type { ACPPreset } from "../../../bindings/magpie/internal/app";
import { Input } from "../ui/input";
import { cn } from "../../lib/utils";

interface AcpSectionProps {
  presets: ACPPreset[];
  preset: string;
  command: string;
  args: string;
  env: string;
  onSelectPreset: (preset: ACPPreset) => void;
  onChangeCommand: (val: string) => void;
  onChangeArgs: (val: string) => void;
  onChangeEnv: (val: string) => void;
}

export function AcpSection({
  presets,
  preset,
  command,
  args,
  env,
  onSelectPreset,
  onChangeCommand,
  onChangeArgs,
  onChangeEnv,
}: AcpSectionProps) {
  return (
    <section className="grid grid-cols-1 gap-8 py-16 md:grid-cols-12 lg:py-24">
      <div className="md:col-span-4">
        <h2 className="font-serif text-xl font-normal text-foreground">ACP 助理</h2>
      </div>
      <div className="space-y-5 md:col-span-8">
        <div className="flex flex-wrap gap-2">
          {presets.map((p) => {
            const active = preset === p.id;
            return (
              <button
                key={p.id}
                type="button"
                onClick={() => onSelectPreset(p)}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors cursor-pointer",
                  active
                    ? "border-accent bg-accent/12 text-accent"
                    : "border-border text-muted-foreground hover:border-border-strong hover:text-foreground",
                )}
              >
                <span>{p.name}</span>
                {p.id !== "custom" && (
                  <span
                    className={cn(
                      "h-1.5 w-1.5 rounded-full",
                      p.installed ? "bg-emerald-600" : "bg-muted-foreground/40",
                    )}
                  />
                )}
              </button>
            );
          })}
        </div>

        <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
          <div>
            <label className="mb-2 block text-xs text-muted-foreground">启动命令</label>
            <Input
              value={command}
              onChange={(e) => onChangeCommand(e.target.value)}
              placeholder="codebuddy"
              className="font-mono text-xs"
            />
          </div>
          <div className="sm:col-span-2">
            <label className="mb-2 block text-xs text-muted-foreground">命令参数</label>
            <Input
              value={args}
              onChange={(e) => onChangeArgs(e.target.value)}
              placeholder="--acp"
              className="font-mono text-xs"
            />
          </div>
        </div>

        <div>
          <label className="mb-2 block text-xs text-muted-foreground">
            附加环境变量（每行 KEY=VALUE）
          </label>
          <Input
            value={env}
            onChange={(e) => onChangeEnv(e.target.value)}
            placeholder="可选"
            className="font-mono text-xs"
          />
        </div>
      </div>
    </section>
  );
}
