"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { isProfileRequired } from "@/components/providers/query-provider";
import { type Locale, localePath } from "@/i18n/locales";
import { keys } from "@/lib/queries/keys";
import { useSession } from "@/lib/queries/me";

/**
 * Today and My applications need a complete profile (FR-012). `true` means this page is on its way to onboarding step 1
 * (the resume rule there forwards to step 2 when only its fields are missing), so it must paint its loading state and
 * never an error.
 *
 * Two triggers: the session says `profile_complete === false`, or one of the page's queries came back 409
 * `profile_required` (a stale session). The second refreshes the session first, so onboarding decides on what the
 * server holds now and the two guards cannot send the user back and forth.
 */
export function useProfileRedirect(locale: Locale, error?: unknown): boolean {
  const router = useRouter();
  const queryClient = useQueryClient();
  const session = useSession();
  const incomplete = session.data?.onboarding.profile_complete === false;
  const required = isProfileRequired(error);
  const target = `${localePath(locale)}/onboarding`;

  useEffect(() => {
    if (incomplete) {
      router.replace(target);
    } else if (required) {
      void queryClient.refetchQueries({ queryKey: keys.me.session() }).then(() => {
        router.replace(target);
      });
    }
  }, [incomplete, required, router, queryClient, target]);

  return incomplete || required;
}
