"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { research, toApiError } from "@/lib/api";
import type { ApiError } from "@/lib/api";
import { DEFAULT_SCAN_LIMITS, SCAN_LIMIT_CAPS } from "@/lib/constants";
import { PageHeader } from "@/components/ui/PageHeader";
import { Button } from "@/components/ui/Button";
import { Card, CardHeader } from "@/components/ui/Card";
import { Field, controlClass } from "@/components/ui/Field";

interface FormState {
  name: string;
  objective: string;
  repoQueries: string;
  issueQueries: string;
  language: string;
  minStars: string;
  maxRepoAgeDays: string;
  maxRepositories: string;
  maxIssuesPerRepo: string;
  maxCommentsPerIssue: string;
  maxSearchPages: string;
}

function initialForm(): FormState {
  return {
    name: "",
    objective: "",
    repoQueries: "",
    issueQueries: "",
    language: "",
    minStars: "0",
    maxRepoAgeDays: "0",
    maxRepositories: String(DEFAULT_SCAN_LIMITS.max_repositories),
    maxIssuesPerRepo: String(DEFAULT_SCAN_LIMITS.max_issues_per_repo),
    maxCommentsPerIssue: String(DEFAULT_SCAN_LIMITS.max_comments_per_issue),
    maxSearchPages: String(DEFAULT_SCAN_LIMITS.max_search_pages),
  };
}

/** Split a comma-separated input into a trimmed, de-duplicated list. */
function toList(raw: string): string[] {
  return Array.from(
    new Set(
      raw
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean),
    ),
  );
}

export default function NewScanPage() {
  const router = useRouter();
  const [form, setForm] = useState<FormState>(initialForm);
  const [submitting, setSubmitting] = useState(false);
  const [apiError, setApiError] = useState<ApiError | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  const set = (key: keyof FormState, value: string) =>
    setForm((f) => ({ ...f, [key]: value }));

  function validate(): boolean {
    const e: Record<string, string> = {};
    if (form.name.trim().length < 2)
      e.name = "Name must be at least 2 characters.";
    if (form.objective.trim().length < 10)
      e.objective = "Objective must be at least 10 characters.";
    if (toList(form.repoQueries).length === 0)
      e.repoQueries = "Provide at least one repository query.";
    if (Number.isNaN(Number(form.minStars)) || Number(form.minStars) < 0)
      e.minStars = "Must be 0 or more.";
    if (Number.isNaN(Number(form.maxRepoAgeDays)) || Number(form.maxRepoAgeDays) < 0)
      e.maxRepoAgeDays = "Must be 0 or more.";
    const caps: Array<[keyof FormState, number]> = [
      ["maxRepositories", SCAN_LIMIT_CAPS.max_repositories],
      ["maxIssuesPerRepo", SCAN_LIMIT_CAPS.max_issues_per_repo],
      ["maxCommentsPerIssue", SCAN_LIMIT_CAPS.max_comments_per_issue],
      ["maxSearchPages", SCAN_LIMIT_CAPS.max_search_pages],
    ];
    for (const [key, cap] of caps) {
      const v = Number(form[key] || "0");
      if (Number.isNaN(v) || v < 0) e[key] = "Must be 0 or more.";
      else if (v > cap) e[key] = `Maximum is ${cap}.`;
    }
    setFieldErrors(e);
    return Object.keys(e).length === 0;
  }

  async function onSubmit() {
    setApiError(null);
    if (!validate()) return;
    setSubmitting(true);
    try {
      const { scan } = await research.create({
        name: form.name.trim(),
        objective: form.objective.trim(),
        repo_queries: toList(form.repoQueries),
        issue_queries: toList(form.issueQueries),
        language: form.language.trim() || undefined,
        min_stars: Number(form.minStars) || 0,
        max_repo_age_days: Number(form.maxRepoAgeDays) || 0,
        limits: {
          max_repositories: Number(form.maxRepositories),
          max_issues_per_repo: Number(form.maxIssuesPerRepo),
          max_comments_per_issue: Number(form.maxCommentsPerIssue),
          max_search_pages: Number(form.maxSearchPages),
        },
      });
      router.push(`/research/${scan.id}`);
    } catch (err) {
      setApiError(toApiError(err));
      setSubmitting(false);
    }
  }

  return (
    <>
      <PageHeader
        title="New research scan"
        description="Define what to look for and how deep to go."
      />

      {apiError && (
        <div className="mb-4">
          <Card>
            <CardHeader title="Couldn't create the scan" />
            <div className="px-4 py-3 sm:px-5">
              <p className="text-sm text-neutral-600">{apiError.message}</p>
              <code className="mt-1 block font-mono text-xs text-neutral-400">
                {apiError.code}
              </code>
            </div>
          </Card>
        </div>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <Card>
            <CardHeader title="Scan configuration" />
            <div className="space-y-4 p-4 sm:p-5">
              <Field
                label="Name"
                htmlFor="name"
                error={fieldErrors.name}
                hint="A short label for this scan."
              >
                <input
                  id="name"
                  className={controlClass}
                  value={form.name}
                  onChange={(e) => set("name", e.target.value)}
                  placeholder="e.g. Postgres extension pain points"
                />
              </Field>

              <Field
                label="Objective"
                htmlFor="objective"
                error={fieldErrors.objective}
                hint="What problem are you trying to understand? (min 10 characters)"
              >
                <textarea
                  id="objective"
                  className={controlClass + " min-h-[80px] resize-y"}
                  value={form.objective}
                  onChange={(e) => set("objective", e.target.value)}
                  placeholder="Find recurring developer complaints about configuring Postgres extensions."
                />
              </Field>

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <Field
                  label="Repository queries"
                  htmlFor="repoQueries"
                  error={fieldErrors.repoQueries}
                  hint="Comma-separated GitHub search terms for repositories."
                >
                  <input
                    id="repoQueries"
                    className={controlClass}
                    value={form.repoQueries}
                    onChange={(e) => set("repoQueries", e.target.value)}
                    placeholder="postgres extension, kubernetes operator"
                  />
                </Field>
                <Field
                  label="Issue queries"
                  htmlFor="issueQueries"
                  hint="Optional. Comma-separated issue search terms."
                >
                  <input
                    id="issueQueries"
                    className={controlClass}
                    value={form.issueQueries}
                    onChange={(e) => set("issueQueries", e.target.value)}
                    placeholder="slow, memory leak, flaky test"
                  />
                </Field>
              </div>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                <Field label="Language filter" htmlFor="language" hint="Optional. e.g. Go, Rust">
                  <input
                    id="language"
                    className={controlClass}
                    value={form.language}
                    onChange={(e) => set("language", e.target.value)}
                  />
                </Field>
                <Field
                  label="Min stars"
                  htmlFor="minStars"
                  error={fieldErrors.minStars}
                >
                  <input
                    id="minStars"
                    type="number"
                    min={0}
                    className={controlClass}
                    value={form.minStars}
                    onChange={(e) => set("minStars", e.target.value)}
                  />
                </Field>
                <Field
                  label="Max repo age (days)"
                  htmlFor="maxRepoAgeDays"
                  error={fieldErrors.maxRepoAgeDays}
                  hint="0 = no limit"
                >
                  <input
                    id="maxRepoAgeDays"
                    type="number"
                    min={0}
                    className={controlClass}
                    value={form.maxRepoAgeDays}
                    onChange={(e) => set("maxRepoAgeDays", e.target.value)}
                  />
                </Field>
              </div>

              <div className="border-t border-neutral-100 pt-4">
                <h4 className="mb-3 text-xs font-semibold uppercase tracking-wide text-neutral-400">
                  Collection limits
                </h4>
                <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                  <Field
                    label="Repos"
                    htmlFor="maxRepositories"
                    error={fieldErrors.maxRepositories}
                    hint={`max ${SCAN_LIMIT_CAPS.max_repositories}`}
                  >
                    <input
                      id="maxRepositories"
                      type="number"
                      min={0}
                      className={controlClass}
                      value={form.maxRepositories}
                      onChange={(e) => set("maxRepositories", e.target.value)}
                    />
                  </Field>
                  <Field
                    label="Issues / repo"
                    htmlFor="maxIssuesPerRepo"
                    error={fieldErrors.maxIssuesPerRepo}
                    hint={`max ${SCAN_LIMIT_CAPS.max_issues_per_repo}`}
                  >
                    <input
                      id="maxIssuesPerRepo"
                      type="number"
                      min={0}
                      className={controlClass}
                      value={form.maxIssuesPerRepo}
                      onChange={(e) => set("maxIssuesPerRepo", e.target.value)}
                    />
                  </Field>
                  <Field
                    label="Comments / issue"
                    htmlFor="maxCommentsPerIssue"
                    error={fieldErrors.maxCommentsPerIssue}
                    hint={`max ${SCAN_LIMIT_CAPS.max_comments_per_issue}`}
                  >
                    <input
                      id="maxCommentsPerIssue"
                      type="number"
                      min={0}
                      className={controlClass}
                      value={form.maxCommentsPerIssue}
                      onChange={(e) => set("maxCommentsPerIssue", e.target.value)}
                    />
                  </Field>
                  <Field
                    label="Search pages"
                    htmlFor="maxSearchPages"
                    error={fieldErrors.maxSearchPages}
                    hint={`max ${SCAN_LIMIT_CAPS.max_search_pages}`}
                  >
                    <input
                      id="maxSearchPages"
                      type="number"
                      min={0}
                      className={controlClass}
                      value={form.maxSearchPages}
                      onChange={(e) => set("maxSearchPages", e.target.value)}
                    />
                  </Field>
                </div>
              </div>

              <div className="flex items-center justify-between border-t border-neutral-100 pt-4">
                <Link
                  href="/research"
                  className="text-sm text-neutral-500 hover:text-neutral-700"
                >
                  Cancel
                </Link>
                <Button
                  variant="primary"
                  onClick={onSubmit}
                  loading={submitting}
                >
                  Create scan
                </Button>
              </div>
            </div>
          </Card>
        </div>

        <div className="lg:col-span-1">
          <Card>
            <CardHeader title="How it works" />
            <div className="p-4 text-sm text-neutral-500 sm:p-5">
              <ol className="list-inside list-decimal space-y-2">
                <li>The backend discovers repositories matching your queries.</li>
                <li>It collects issues and comments up to your limits.</li>
                <li>Each record is stored as evidence and classified.</li>
                <li>Opportunities are scored from the signals.</li>
              </ol>
              <p className="mt-4 text-xs text-neutral-400">
                After creating, open the scan to start it and watch progress.
              </p>
            </div>
          </Card>
        </div>
      </div>
    </>
  );
}
