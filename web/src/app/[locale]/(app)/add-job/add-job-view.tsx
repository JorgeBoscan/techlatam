"use client";

import { useSearchParams } from "next/navigation";
import { type ReactElement, Suspense } from "react";

import { AddJobDialog, parseFrom } from "@/components/app/add-job/add-job-dialog";
import type { Locale } from "@/i18n/locales";

function AddJobFromUrl({ locale }: { readonly locale: Locale }): ReactElement {
  return <AddJobDialog locale={locale} from={parseFrom(useSearchParams().get("from"))} />;
}

/** `useSearchParams` needs a `Suspense` boundary in a static export; nothing is drawn until the URL is read. */
export function AddJobView({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Suspense fallback={null}>
      <AddJobFromUrl locale={locale} />
    </Suspense>
  );
}
