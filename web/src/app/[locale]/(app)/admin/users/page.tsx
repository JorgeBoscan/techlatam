import { Suspense } from "react";

import { assertSupportedLocale } from "@/i18n/locales";

import { AdminUsers } from "./admin-users";

/**
 * Users and waitlist (F11), built from `docs/design/pages/AdminUsers.dc.html`. Admins only; the API enforces it. The
 * `Suspense` is the one Next's static export needs around `useSearchParams` (`?created=today`).
 */
export default async function AdminUsersPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return (
    <Suspense fallback={null}>
      <AdminUsers locale={assertSupportedLocale(rawLocale)} />
    </Suspense>
  );
}
