import type { SiteCheckResult } from "../../../bindings/magpie/internal/app";
import { Button } from "../ui/button";
import { cn } from "../../lib/utils";

interface ConnectivitySectionProps {
  totalSites: number;
  testingBatch: boolean;
  results: SiteCheckResult[];
  onTestRoute: () => void;
  onTestAll: () => void;
  onRetestOne: (siteName: string) => void;
}

export function ConnectivitySection({
  totalSites,
  testingBatch,
  results,
  onTestRoute,
  onTestAll,
  onRetestOne,
}: ConnectivitySectionProps) {
  return (
    <section className="grid grid-cols-1 gap-8 py-10 md:grid-cols-12">
      <div className="md:col-span-4">
        <h2 className="font-serif text-xl font-normal text-foreground">站点连通性</h2>
      </div>
      <div className="space-y-5 md:col-span-8">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={onTestRoute}
              disabled={testingBatch}
            >
              {testingBatch ? "测试中..." : "测试当前路由"}
            </Button>
            <Button size="sm" onClick={onTestAll} disabled={testingBatch}>
              {testingBatch ? "测试中..." : `测试全部 ${totalSites} 站`}
            </Button>
          </div>
          {results.length > 0 && (
            <span className="rounded-full bg-secondary-soft px-2.5 py-0.5 font-mono text-xs text-secondary">
              可达 {results.filter((r) => r.ok).length} / {results.length}
            </span>
          )}
        </div>

        {results.length > 0 && (
          <div className="grid grid-cols-1 gap-x-8 gap-y-2 border-t border-border pt-4 sm:grid-cols-2">
            {results.map((res) => (
              <button
                key={res.site}
                type="button"
                title={`${res.url}（点击重测）`}
                onClick={() => onRetestOne(res.site)}
                className="flex items-center justify-between gap-3 border-b border-border/50 py-2 text-left transition-colors hover:bg-surface/60 cursor-pointer"
              >
                <span className="flex items-center gap-2 truncate text-xs text-foreground">
                  <span
                    className={cn(
                      "h-1.5 w-1.5 shrink-0 rounded-full",
                      res.ok ? "bg-secondary" : "bg-destructive",
                    )}
                  />
                  <span className="truncate">{res.displayName}</span>
                </span>
                <span
                  className={cn(
                    "max-w-[170px] truncate font-mono text-[11px]",
                    res.ok ? "text-muted-foreground" : "text-destructive",
                  )}
                >
                  {res.message}
                </span>
              </button>
            ))}
          </div>
        )}
      </div>
    </section>
  );
}
