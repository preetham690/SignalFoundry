import type { Metadata } from "next";
import { Suspense } from "react";
import { Geist, Geist_Mono } from "next/font/google";
import "./globals.css";
import AppShell from "@/components/layout/AppShell";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: {
    default: "SignalFoundry",
    template: "%s · SignalFoundry",
  },
  description:
    "Local-first research platform that discovers and scores software product opportunities from public GitHub signals.",
};

// This is a data-driven dashboard: every route streams its content from the
// local backend at request time, and the shared AppShell (Sidebar) plus the
// [id] / filtered pages read URL data (usePathname / useParams /
// useSearchParams) inside client components. Disable "instant" rendering so
// these blocking client hooks don't prevent the routes from building. This is
// the cacheComponents-compatible alternative to `export const dynamic`.
export const instant = false;

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html
      lang="en"
      className={`${geistSans.variable} ${geistMono.variable} h-full antialiased`}
    >
      <body className="min-h-full">
        <Suspense
          fallback={
            <div className="flex min-h-full items-center justify-center text-sm text-neutral-500">
              Loading…
            </div>
          }
        >
          <AppShell>{children}</AppShell>
        </Suspense>
      </body>
    </html>
  );
}
