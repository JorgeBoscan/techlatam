import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";

import { OAuthRedirect } from "./oauth-redirect";

export const metadata: Metadata = {
  title: t("en", "oauth", "loading"),
  robots: { index: false, follow: false },
};

/** Where the API sends the browser after `/v1/oauth/authorize`: language-neutral, like `/`, then on to the locale page. */
export default function OAuthRootPage(): React.ReactElement {
  return <OAuthRedirect />;
}
