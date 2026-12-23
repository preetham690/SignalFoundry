import type { ReactElement } from "react";

// Inline SVG icons (Heroicons-style, 20x20, currentColor) used by the
// sidebar and small UI accents.

export type IconComponent = (props: { className?: string }) => ReactElement;

export const OverviewIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M10.75 2.75a.75.75 0 0 0-1.5 0V5H5.75a1.75 1.75 0 0 0-1.75 1.75H8.25v1.5H4v8.25c0 .966.784 1.75 1.75 1.75h8.5c.966 0 1.75-.784 1.75-1.75V8.25h-4.25V6.75H16A1.75 1.75 0 0 0 16 5h-3.5V2.75Z" />
  </svg>
);

export const EvidenceIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M5.5 2h9A2.5 2.5 0 0 1 17 4.5v11a2.5 2.5 0 0 1-2.5 2.5h-9A2.5 2.5 0 0 1 3 15.5v-11A2.5 2.5 0 0 1 5.5 2Zm0 1.5a1 1 0 0 0-1 1v11a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-11a1 1 0 0 0-1-1h-9ZM6.75 7A.75.75 0 0 1 7.5 6.25h5a.75.75 0 0 1 0 1.5h-5A.75.75 0 0 1 6.75 7Zm0 2.75a.75.75 0 0 1 .75-.75h5a.75.75 0 0 1 0 1.5h-5a.75.75 0 0 1-.75-.75Zm0 2.75a.75.75 0 0 1 .75-.75h3a.75.75 0 0 1 0 1.5h-3a.75.75 0 0 1-.75-.75Z" />
  </svg>
);

export const OpportunityIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M10 1.5 3.5 5v10L10 18.5 16.5 15V5L10 1.5Zm0 1.83 4.67 2.58V14L10 16.58 5.33 14V5.91L10 3.33Z" />
    <path d="M10 7a3 3 0 0 1 2.83 2h1.67a4.5 4.5 0 0 0-9 0H7.17A3 3 0 0 1 10 7Zm-1.5 5h3a.75.75 0 0 1 0 1.5h-3a.75.75 0 0 1 0-1.5Z" />
  </svg>
);

export const ScansIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M3 3.5A1.5 1.5 0 0 1 4.5 2h11A1.5 1.5 0 0 1 17 3.5v13a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 3 16.5v-13Zm1.5 0v13h11v-13h-11Zm1.75 4a.75.75 0 0 1 1.5 0v5.5a.75.75 0 0 1-1.5 0V7.5Zm3.25-2.5a.75.75 0 0 1 1.5 0v8a.75.75 0 0 1-1.5 0V5Zm3.25 1.5a.75.75 0 0 1 1.5 0v6.5a.75.75 0 0 1-1.5 0V6.5Z" />
  </svg>
);

export const PlusIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M10 4a1 1 0 0 1 1 1v4h4a1 1 0 1 1 0 2h-4v4a1 1 0 1 1-2 0v-4H5a1 1 0 1 1 0-2h4V5a1 1 0 0 1 1-1Z" />
  </svg>
);

export const SettingsIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M6.75 3.25A.75.75 0 0 0 6 4v1a.75.75 0 0 0 .75.75h1.5A.75.75 0 0 1 9 6.5v1.5a.75.75 0 0 0 .75.75h1A.75.75 0 0 1 11.5 9v1.5a.75.75 0 0 0 .75.75h1a.75.75 0 0 0 .75-.75v-1a.75.75 0 0 1 .75-.75h1.5A.75.75 0 0 0 16.75 9V4a.75.75 0 0 0-.75-.75h-9a.75.75 0 0 0-.25.002Z" />
    <path d="M8.5 8A2.5 2.5 0 1 0 8.5 13 2.5 2.5 0 0 0 8.5 8Zm-1 2.5a1.5 1.5 0 1 1 3 0 1.5 1.5 0 0 1-3 0Z" />
  </svg>
);

export const MenuIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M3 5a1 1 0 0 1 1-1h12a1 1 0 1 1 0 2H4a1 1 0 0 1-1-1Zm0 5a1 1 0 0 1 1-1h12a1 1 0 1 1 0 2H4a1 1 0 0 1-1-1Zm1 4a1 1 0 1 0 0 2h12a1 1 0 1 0 0-2H4Z" />
  </svg>
);

export const GitHubIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
    <path d="M12 2C6.48 2 2 6.58 2 12.25c0 4.53 2.87 8.37 6.84 9.73.5.09.68-.22.68-.49 0-.23-.01-.85-.01-1.67-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.5-1.11-1.5-.91-.63.07-.62.07-.62 1 .07 1.53 1.05 1.53 1.05.89 1.57 2.34 1.12 2.91.85.09-.66.35-1.11.63-1.37-2.22-.26-4.55-1.14-4.55-5.07 0-1.12.39-2.03 1.03-2.75-.1-.26-.45-1.3.1-2.7 0 0 .84-.28 2.75 1.05a9.4 9.4 0 0 1 5 0c1.91-1.33 2.75-1.05 2.75-1.05.55 1.4.2 2.44.1 2.7.64.72 1.03 1.63 1.03 2.75 0 3.94-2.34 4.8-4.57 5.06.36.31.68.92.68 1.86 0 1.34-.01 2.42-.01 2.75 0 .27.18.59.69.48A10.26 10.26 0 0 0 22 12.25C22 6.58 17.52 2 12 2Z" />
  </svg>
);

export const ExternalIcon: IconComponent = ({ className }) => (
  <svg className={className} viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
    <path d="M11 3a1 1 0 0 0-1.6.8L9 6H6.5A2.5 2.5 0 0 0 4 8.5v7A2.5 2.5 0 0 0 6.5 18h7a2.5 2.5 0 0 0 2.5-2.5V13a1 1 0 1 0-2 0v2.5a.5.5 0 0 1-.5.5h-7a.5.5 0 0 1-.5-.5v-7a.5.5 0 0 1 .5-.5H9.5a1 1 0 0 0 .98-.79l.36-1.81A1 1 0 0 0 11 3Z" />
    <path d="M14.7 3a1 1 0 0 1 1.4 0l3.3 3.3a1 1 0 1 1-1.4 1.4l-.85-.85v3.65a1 1 0 1 1-2 0v-5.5l-.55.55a1 1 0 1 1-1.4-1.4l2-2Z" />
  </svg>
);
