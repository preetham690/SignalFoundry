"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { cx } from "@/lib/cx";
import {
  EvidenceIcon,
  MenuIcon,
  OpportunityIcon,
  OverviewIcon,
  PlusIcon,
  ScansIcon,
  SettingsIcon,
  type IconComponent,
} from "@/components/ui/icons";

interface NavItem {
  href: string;
  label: string;
  icon: IconComponent;
  match: (pathname: string) => boolean;
}

interface NavSection {
  title: string;
  items: NavItem[];
}

const SECTIONS: NavSection[] = [
  {
    title: "Workspace",
    items: [
      {
        href: "/",
        label: "Overview",
        icon: OverviewIcon,
        match: (p) => p === "/",
      },
      {
        href: "/evidence",
        label: "Evidence",
        icon: EvidenceIcon,
        match: (p) => p.startsWith("/evidence"),
      },
      {
        href: "/opportunities",
        label: "Opportunities",
        icon: OpportunityIcon,
        match: (p) => p.startsWith("/opportunities"),
      },
    ],
  },
  {
    title: "Research",
    items: [
      {
        href: "/research",
        label: "Scans",
        icon: ScansIcon,
        match: (p) => p.startsWith("/research") && p !== "/research/new",
      },
      {
        href: "/research/new",
        label: "New scan",
        icon: PlusIcon,
        match: (p) => p === "/research/new",
      },
    ],
  },
  {
    title: "System",
    items: [
      {
        href: "/settings",
        label: "Settings",
        icon: SettingsIcon,
        match: (p) => p.startsWith("/settings"),
      },
    ],
  },
];

interface SidebarProps {
  className?: string;
  onNavigate?: () => void;
}

export default function Sidebar({ className, onNavigate }: SidebarProps) {
  const pathname = usePathname();
  return (
    <aside
      className={cx(
        "flex h-full w-60 flex-col border-r border-neutral-200 bg-white",
        className,
      )}
    >
      {/* Brand */}
      <div className="flex items-center gap-2.5 px-5 py-4">
        <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-neutral-900 text-sm font-bold text-white">
          SF
        </div>
        <div className="leading-tight">
          <div className="text-sm font-semibold text-neutral-900">
            SignalFoundry
          </div>
          <div className="text-[11px] text-neutral-400">Research platform</div>
        </div>
      </div>

      {/* Navigation */}
      <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-2">
        {SECTIONS.map((section) => (
          <div key={section.title}>
            <div className="px-2 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-neutral-400">
              {section.title}
            </div>
            <ul className="space-y-0.5">
              {section.items.map((item) => {
                const active = item.match(pathname);
                const Icon = item.icon;
                return (
                  <li key={item.href}>
                    <Link
                      href={item.href}
                      onClick={onNavigate}
                      className={cx(
                        "flex items-center gap-2.5 rounded-md px-2 py-2 text-sm font-medium transition-colors",
                        active
                          ? "bg-neutral-100 text-neutral-900"
                          : "text-neutral-500 hover:bg-neutral-50 hover:text-neutral-900",
                      )}
                    >
                      <Icon
                        className={cx(
                          "h-4 w-4 shrink-0",
                          active ? "text-neutral-700" : "text-neutral-400",
                        )}
                      />
                      {item.label}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      {/* Footer */}
      <div className="border-t border-neutral-200 px-5 py-3">
        <p className="text-[11px] text-neutral-400">
          Local-first · Go + SQLite
        </p>
      </div>
    </aside>
  );
}

export { MenuIcon };
