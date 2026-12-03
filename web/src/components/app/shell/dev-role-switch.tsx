"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { getMockRole, type MockRole, setMockRole } from "@/lib/api-mock/role";

/**
 * Switching between WP06's seeded user and admin sessions is a
 * development affordance, not a product feature (T059): there is no
 * sign-in flow that produces an admin session, by design (PRD F1 —
 * admins are named by the maintainer, never self-service). This surface
 * exists only so `nav-items.test.ts`/`app-shell.test.tsx` and local
 * development can reach the admin role at all.
 *
 * `if (process.env.NODE_ENV === "production") return null;` (rather
 * than wrapping the body in the opposite condition) still leaves this
 * component unreachable in a production build: Next's build replaces
 * `process.env.NODE_ENV` with the literal `"production"`, which turns
 * this into `if (true) return null`, and the minifier then treats
 * every line after it as dead code. `dev-role-switch.test.tsx` asserts
 * both branches directly rather than relying on reading the built
 * output, since `make build`'s bundle isn't practical to inspect from a
 * unit test.
 */
export function DevRoleSwitch({ locale }: { readonly locale: Locale }): React.ReactElement | null {
  const queryClient = useQueryClient();
  const [role, setRole] = useState<MockRole>(getMockRole());

  if (process.env.NODE_ENV === "production") {
    return null;
  }

  function switchRole(next: MockRole): void {
    setMockRole(next);
    setRole(next);
    // Every role has its own fixture state (profile, preferences,
    // tokens, application statuses) in WP06's stand-in — clearing the
    // cache forces every screen to refetch against the newly active
    // one instead of showing the previous role's cached data.
    queryClient.clear();
  }

  return (
    <div className="fixed bottom-16 left-2 z-50 flex items-center gap-1 rounded-[8px] border border-border bg-surface p-1 text-xs md:bottom-2">
      <span className="px-1 text-muted">{t(locale, "account", "devRoleSwitch.label")}</span>
      <button
        type="button"
        onClick={() => {
          switchRole("user");
        }}
        aria-pressed={role === "user"}
        className="min-h-8 rounded-[6px] px-2 font-medium text-text data-[active=true]:bg-chip"
        data-active={role === "user"}
      >
        {t(locale, "account", "devRoleSwitch.user")}
      </button>
      <button
        type="button"
        onClick={() => {
          switchRole("admin");
        }}
        aria-pressed={role === "admin"}
        className="min-h-8 rounded-[6px] px-2 font-medium text-text data-[active=true]:bg-chip"
        data-active={role === "admin"}
      >
        {t(locale, "account", "devRoleSwitch.admin")}
      </button>
    </div>
  );
}
