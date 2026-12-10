import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";

import { CallbackView } from "./callback-view";

export const metadata: Metadata = {
  title: t("en", "account", "callback.signingIn"),
  robots: { index: false, follow: false },
};

/** Where the hosted sign-in sends the browser back to (static export; not locale-prefixed, like `/`). */
export default function AuthCallbackPage(): React.ReactElement {
  return <CallbackView />;
}
