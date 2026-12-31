import { Loader2 } from "lucide-react";
import { motion } from "motion/react";
import { SUBTLE_FADE } from "../../lib/motion";
import { cn } from "../../lib/utils";

interface TableSkeletonProps {
  rows?: number;
  columns?: number;
  label?: string;
  className?: string;
}

export function TableSkeleton({
  rows = 6,
  columns = 5,
  label = "加载中...",
  className,
}: TableSkeletonProps) {
  return (
    <motion.div
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={SUBTLE_FADE}
      className={cn("space-y-4 py-4", className)}
    >
      <div className="flex items-center gap-2 text-xs text-muted-foreground">
        <Loader2 className="h-3.5 w-3.5 animate-spin text-accent" />
        <span className="font-mono">{label}</span>
      </div>
      <div className="divide-y divide-border/60 border-t border-border">
        {Array.from({ length: rows }).map((_, rowIdx) => (
          <div key={rowIdx} className="flex items-center gap-6 py-4">
            {Array.from({ length: columns }).map((__, colIdx) => (
              <div
                key={colIdx}
                className={cn(
                  "h-3.5 animate-pulse rounded-sm bg-surface",
                  colIdx === 0 ? "w-1/4" : colIdx === columns - 1 ? "ml-auto w-16" : "w-1/6",
                )}
              />
            ))}
          </div>
        ))}
      </div>
    </motion.div>
  );
}

export function GallerySkeleton({ count = 10 }: { count?: number }) {
  return (
    <motion.div
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={SUBTLE_FADE}
      className="mt-10 grid grid-cols-2 gap-6 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 lg:gap-8"
    >
      {Array.from({ length: count }).map((_, idx) => (
        <div key={idx} className="flex flex-col space-y-3">
          <div className="aspect-[3/4] w-full animate-pulse rounded-lg border border-border bg-surface" />
          <div className="space-y-1.5">
            <div className="h-3 w-20 animate-pulse rounded-sm bg-surface" />
            <div className="h-3.5 w-4/5 animate-pulse rounded-sm bg-surface" />
          </div>
        </div>
      ))}
    </motion.div>
  );
}

export function PageLoading({ label = "加载中..." }: { label?: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-28 text-muted-foreground">
      <Loader2 className="h-5 w-5 animate-spin text-accent" />
      <span className="font-mono text-xs">{label}</span>
    </div>
  );
}
