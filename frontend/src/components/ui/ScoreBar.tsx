import { Badge } from "@/components/ui/Badge";
import { ProgressBar } from "@/components/ui/ProgressBar";
import { SCORE_DIMENSIONS } from "@/lib/constants";
import { scoreTone } from "@/lib/tones";
import type { ScoreDimension } from "@/lib/types";

interface ScoreBarProps {
  dimension: ScoreDimension;
  score: number;
  explanation?: string;
  isManual?: boolean;
}

export function ScoreBar({
  dimension,
  score,
  explanation,
  isManual,
}: ScoreBarProps) {
  const info = SCORE_DIMENSIONS.find((d) => d.key === dimension);
  const max = info?.max ?? 0;
  const label = info?.label ?? dimension;
  const tone = scoreTone((score / Math.max(1, max)) * 100);
  return (
    <div>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="text-sm font-medium text-neutral-700">{label}</span>
          {isManual && <Badge tone="violet">manual</Badge>}
        </div>
        <span className="tnum text-sm text-neutral-500">
          {score} / {max}
        </span>
      </div>
      <ProgressBar value={score} max={max} tone={tone} className="mt-1.5" />
      {explanation && (
        <p className="mt-1.5 text-xs leading-relaxed text-neutral-500">
          {explanation}
        </p>
      )}
    </div>
  );
}
