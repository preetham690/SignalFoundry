import type { ReactNode } from "react";
import { Card } from "@/components/ui/Card";

interface StatProps {
  label: string;
  value: ReactNode;
  hint?: string;
  icon?: ReactNode;
}

export function Stat({ label, value, hint, icon }: StatProps) {
  return (
    <Card className="p-4 sm:p-5">
      <div className="flex items-center justify-between">
        <span className="text-xs font-medium uppercase tracking-wide text-neutral-500">
          {label}
        </span>
        {icon && <span className="text-neutral-400">{icon}</span>}
      </div>
      <div className="tnum mt-2 text-2xl font-semibold text-neutral-900">
        {value}
      </div>
      {hint && <div className="mt-1 text-xs text-neutral-500">{hint}</div>}
    </Card>
  );
}
