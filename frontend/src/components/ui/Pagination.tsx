import { Button } from "@/components/ui/Button";

interface PaginationProps {
  page: number;
  total: number;
  limit: number;
  canPrev: boolean;
  canNext: boolean;
  onPageChange: (page: number) => void;
}

export function Pagination({
  page,
  total,
  limit,
  canPrev,
  canNext,
  onPageChange,
}: PaginationProps) {
  const pages = limit > 0 ? Math.max(1, Math.ceil(total / limit)) : 1;
  return (
    <div className="flex flex-col gap-3 pt-1 sm:flex-row sm:items-center sm:justify-between">
      <div className="text-xs text-neutral-500">
        {total.toLocaleString()} result{total === 1 ? "" : "s"} · page{" "}
        <span className="tnum font-medium text-neutral-700">{page}</span> of{" "}
        <span className="tnum">{pages}</span>
      </div>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          onClick={() => onPageChange(page - 1)}
          disabled={!canPrev}
        >
          Previous
        </Button>
        <span className="tnum w-8 text-center text-sm text-neutral-600">
          {page}
        </span>
        <Button
          size="sm"
          onClick={() => onPageChange(page + 1)}
          disabled={!canNext}
        >
          Next
        </Button>
      </div>
    </div>
  );
}
