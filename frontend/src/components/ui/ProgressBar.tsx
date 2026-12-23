import type { Tone } from "@/lib/tones";
import { cx } from "@/lib/cx";

const BAR: Record<Tone, string> = {
  neutral: "bg-neutral-400",
  success: "bg-emerald-500",
  warning: "bg-amber-500",
  danger: "bg-red-500",
  info: "bg-sky-500",
  accent: "bg-indigo-500",
  violet: "bg-violet-500",
};

interface ProgressBarProps {
  value: number;
  max: number;
  tone?: Tone;
  className?: string;
}

export function ProgressBar({
  value,
  max,
  tone = "accent",
  className,
}: ProgressBarProps) {
  const pct = max > 0 ? Math.max(0, Math.min(100, (value / max) * 100)) : 0;
  return (
    <div
      className={cx(
        "h-2 w-full overflow-hidden rounded-full bg-neutral-200",
        className,
      )}
      role="progressbar"
      aria-valuenow={Math.round(pct)}
      aria-valuemin={0}
      aria-valuemax={100}
    >
      <div
        className={cx("h-full rounded-full transition-all", BAR[tone])}
        style={{ width: `${pct}%` }}
      />
    </div>
  );
}
