import { assertSupportedLocale } from "@/i18n/locales";

import { ProfileView } from "./profile-view";

/**
 * Profile and preferences (T093, FR-046). Built from
 * `docs/design/pages/Profile.dc.html`. The design's "Upload your CV" and
 * "Paste a profile" cards are both marked "After v0 · F12" in the design
 * itself — they are not built; "Fill the form" is the only input method
 * this release ships, which also means there is no CV part, and
 * therefore no 30-day/24-hour cooldown (PRD F2) to show. See
 * `profile-view.tsx`'s comment for where that message will live once the
 * CV part exists.
 */
export default async function ProfilePage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="mx-auto flex max-w-[800px] flex-col gap-6 px-5 py-8 sm:px-6">
      <ProfileView locale={locale} />
    </div>
  );
}
