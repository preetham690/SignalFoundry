"use client";

import { useState } from "react";
import { settings } from "@/lib/api";
import { useAsync } from "@/lib/hooks";
import { formatDuration } from "@/lib/format";
import type { LLMTestResult } from "@/lib/types";
import { PageHeader } from "@/components/ui/PageHeader";
import { Card, CardHeader } from "@/components/ui/Card";
import { Button } from "@/components/ui/Button";
import { Badge } from "@/components/ui/Badge";
import { ErrorState } from "@/components/ui/ErrorState";
import { Spinner } from "@/components/ui/Spinner";

export default function SettingsPage() {
  const data = useAsync(() => settings.get(), []);
  const [test, setTest] = useState<LLMTestResult | null>(null);
  const [testing, setTesting] = useState(false);
  const [testErr, setTestErr] = useState<string | null>(null);

  async function runTest() {
    setTesting(true);
    setTest(null);
    setTestErr(null);
    try {
      setTest(await settings.testLLM());
    } catch (e) {
      setTestErr(e instanceof Error ? e.message : "Connection test failed");
    } finally {
      setTesting(false);
    }
  }

  if (data.loading) {
    return (
      <div className="flex flex-col items-center justify-center py-24">
        <Spinner className="h-6 w-6 text-neutral-400" />
        <p className="mt-3 text-sm text-neutral-500">Loading settings…</p>
      </div>
    );
  }

  if (data.error && !data.data) {
    return (
      <>
        <PageHeader title="Settings" description="Backend configuration & status." />
        <ErrorState
          message={data.error.message}
          code={data.error.code}
          title="Couldn't load settings"
          onRetry={data.refetch}
        />
      </>
    );
  }

  const s = data.data!;

  return (
    <>
      <PageHeader
        title="Settings"
        description="LLM and GitHub configuration used by the backend."
        action={
          s.llm.configured ? (
            <Badge tone="success" dot>
              LLM configured
            </Badge>
          ) : (
            <Badge tone="danger" dot>
              LLM not configured
            </Badge>
          )
        }
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardHeader title="Language model" />
            <dl className="divide-y divide-neutral-100">
              <Row label="Provider" value={s.llm.provider || "—"} />
              <Row label="Model" value={s.llm.model || "—"} mono />
              <Row label="Base URL" value={s.llm.base_url || "default"} mono />
              <Row
                label="Timeout"
                value={
                  s.llm.timeout_seconds > 0
                    ? formatDuration(s.llm.timeout_seconds * 1000)
                    : "—"
                }
              />
              <Row
                label="API key"
                value={s.llm.has_key ? "Present" : "Missing"}
                badge={s.llm.has_key ? "success" : "danger"}
              />
            </dl>
            {!s.llm.configured && (
              <div className="border-t border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 sm:px-5">
                No LLM configured. Set{" "}
                <code className="font-mono text-xs">OPENAI_API_KEY</code> on the
                backend and restart it to enable scoring.
              </div>
            )}
          </Card>

          <Card>
            <CardHeader title="Connection test" />
            <div className="p-4 sm:p-5">
              <p className="mb-3 text-sm text-neutral-600">
                Sends a minimal prompt to the configured model to verify the
                backend can reach it.
              </p>
              <Button variant="primary" onClick={runTest} loading={testing}>
                {test?.ok ? "Test again" : "Test connection"}
              </Button>

              {testing && (
                <p className="mt-3 flex items-center gap-2 text-sm text-neutral-500">
                  <Spinner className="h-4 w-4" /> Testing…
                </p>
              )}

              {test && !testing && (
                <div className="mt-3">
                  <Badge tone={test.ok ? "success" : "danger"} dot>
                    {test.ok ? "Success" : "Failed"}
                  </Badge>
                  {test.error && (
                    <p className="mt-2 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
                      {test.error}
                    </p>
                  )}
                  {(test.model || test.provider || test.model_known !== undefined) && (
                    <div className="mt-2 flex flex-wrap gap-4 text-xs text-neutral-500">
                      {test.provider && <span>Provider: {test.provider}</span>}
                      {test.model && <span>Model: {test.model}</span>}
                      {test.model_known !== undefined && (
                        <span>
                          Model known: {test.model_known ? "yes" : "no"}
                        </span>
                      )}
                    </div>
                  )}
                </div>
              )}

              {testErr && !testing && (
                <p className="mt-3 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
                  {testErr}
                </p>
              )}
            </div>
          </Card>
        </div>

        <div className="space-y-6">
          <Card>
            <CardHeader title="GitHub" />
            <dl className="divide-y divide-neutral-100">
              <Row
                label="Authenticated"
                value={s.github.authenticated ? "Yes" : "No"}
                badge={s.github.authenticated ? "success" : "neutral"}
              />
              <Row label="API base" value={s.github.api_base || "—"} mono />
            </dl>
          </Card>

          <Card>
            <CardHeader title="App" />
            <dl className="divide-y divide-neutral-100">
              <Row label="Environment" value={s.app.env || "—"} mono />
              <Row label="Frontend URL" value={s.app.frontend_url || "—"} mono />
            </dl>
          </Card>
        </div>
      </div>
    </>
  );
}

function Row({
  label,
  value,
  mono,
  badge,
}: {
  label: string;
  value: string;
  mono?: boolean;
  badge?: "success" | "danger" | "neutral";
}) {
  return (
    <div className="flex items-center justify-between gap-4 px-4 py-2.5 sm:px-5">
      <dt className="text-xs font-medium uppercase tracking-wide text-neutral-400">
        {label}
      </dt>
      {badge ? (
        <dd>
          <Badge tone={badge}>{value}</Badge>
        </dd>
      ) : (
        <dd
          className={
            "text-sm text-neutral-800 " +
            (mono ? "break-all text-right font-mono text-xs" : "text-right")
          }
        >
          {value}
        </dd>
      )}
    </div>
  );
}
