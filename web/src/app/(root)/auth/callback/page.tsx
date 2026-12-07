import type { Metadata } from "next";

import { CallbackView } from "./callback-view";

export const metadata: Metadata = {
  title: "techlatam",
  robots: { index: false, follow: false },
};

/** Where the hosted sign-in sends the browser back to (static export; not locale-prefixed, like `/`). */
export default function AuthCallbackPage(): React.ReactElement {
  return <CallbackView />;
}
