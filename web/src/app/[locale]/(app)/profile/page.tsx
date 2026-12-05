import { assertSupportedLocale } from "@/i18n/locales";

import { ProfileView } from "./profile-view";

/**
 * Profile (F2, `Profile.dc.html`): the status banner, the three ways to fill it, the CV card and the Preferences
 * card. The main's padding is the design's (32 / 24, and 24 / 16 up to 640 px); the columns are the page's own.
 */
export default async function ProfilePage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="mx-auto flex w-full max-w-[1200px] flex-col gap-5 px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <ProfileView locale={locale} />
    </div>
  );
}
