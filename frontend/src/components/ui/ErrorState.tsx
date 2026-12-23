import { Button } from "@/components/ui/Button";

interface ErrorStateProps {
  message?: string;
  code?: string;
  title?: string;
  onRetry?: () => void;
  retryLabel?: string;
  compact?: boolean;
}

export function ErrorState({
  message,
  code,
  title = "Something went wrong",
  onRetry,
  retryLabel = "Try again",
  compact = false,
}: ErrorStateProps) {
  return (
    <div
      className={
        compact
          ? "rounded-lg border border-red-200 bg-red-50 px-4 py-3"
          : "rounded-xl border border-red-200 bg-red-50 p-5"
      }
    >
      <div className="flex items-start gap-3">
        <svg
          className="mt-0.5 h-5 w-5 shrink-0 text-red-500"
          viewBox="0 0 20 20"
          fill="currentColor"
          aria-hidden="true"
        >
          <path
            fillRule="evenodd"
            d="M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM9 9a1 1 0 1 1 2 0v3a1 1 0 1 1-2 0V9zm1 6a1.25 1.25 0 1 0 0 2.5A1.25 1.25 0 0 0 10 15z"
            clipRule="evenodd"
          />
        </svg>
        <div className="min-w-0 flex-1">
          <h3 className="text-sm font-semibold text-red-800">{title}</h3>
          {message && <p className="mt-1 text-sm text-red-700">{message}</p>}
          {code && (
            <p className="mt-1 font-mono text-xs text-red-500">{code}</p>
          )}
          {onRetry && (
            <div className="mt-3">
              <Button size="sm" variant="secondary" onClick={onRetry}>
                {retryLabel}
              </Button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
