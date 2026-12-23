"use client";

import { useState } from "react";
import type { ReactNode } from "react";
import Sidebar from "@/components/layout/Sidebar";
import { MenuIcon } from "@/components/ui/icons";
import { cx } from "@/lib/cx";

export default function AppShell({ children }: { children: ReactNode }) {
  const [mobileOpen, setMobileOpen] = useState(false);

  return (
    <div className="flex min-h-screen bg-neutral-50">
      {/* Persistent sidebar (desktop) */}
      <Sidebar className="hidden lg:flex lg:sticky lg:top-0 lg:h-screen" />

      {/* Mobile drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <button
            type="button"
            aria-label="Close navigation"
            className="absolute inset-0 bg-neutral-900/40"
            onClick={() => setMobileOpen(false)}
          />
          <Sidebar
            className="absolute left-0 top-0 z-50"
            onNavigate={() => setMobileOpen(false)}
          />
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Mobile top bar */}
        <header className="sticky top-0 z-30 flex items-center gap-3 border-b border-neutral-200 bg-white px-4 py-3 lg:hidden">
          <button
            type="button"
            aria-label="Open navigation"
            onClick={() => setMobileOpen(true)}
            className="rounded-md p-1.5 text-neutral-500 hover:bg-neutral-100"
          >
            <MenuIcon className="h-5 w-5" />
          </button>
          <span className="text-sm font-semibold text-neutral-900">
            SignalFoundry
          </span>
        </header>

        <main className={cx("mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6 lg:px-8")}>
          {children}
        </main>
      </div>
    </div>
  );
}
