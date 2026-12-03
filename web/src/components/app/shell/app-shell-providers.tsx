"use client";

import { QueryProvider } from "@/components/providers/query-provider";
import { SessionProvider } from "@/components/providers/session-provider";
import type { Locale } from "@/i18n/locales";

import { AppShell } from "./app-shell";

/**
 * Wires the query client and the session provider above the shell
 * (T059/T060). Split out from `(app)/layout.tsx` because that file must
 * stay a server component to export `metadata` (T062's `noindex`) — a
 * `"use client"` layout cannot export `metadata`/`generateMetadata`.
 */
export function AppShellProviders({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <QueryProvider>
      <SessionProvider locale={locale}>
        <AppShell locale={locale}>{children}</AppShell>
      </SessionProvider>
    </QueryProvider>
  );
}
