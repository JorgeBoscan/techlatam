"use client";

import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { apiClient } from "@/lib/api-client";

/**
 * Download my data (T095, F21 in v0). Calls `GET /v1/me/export` through
 * `apiClient`'s `responseType: "blob"` seam (api-client.ts's own comment
 * names this route as that seam's reason to exist) and hands the result
 * straight to the browser as a file download.
 *
 * Deliberately not one of WP06's `lib/queries/me.ts` hooks: that file is
 * WP06's owned_files, not this WP's, and nothing there exposes the
 * export today. A local `useMutation` against the shared `apiClient` is
 * the smallest addition that doesn't touch a file this WP doesn't own —
 * flagged in the handover note as a seam WP06/a later WP may want to
 * promote into `me.ts` once another screen needs it too.
 *
 * The response is never parsed (WP03 declared the export schemaless on
 * purpose, data-model.md "Export"): this component only ever calls
 * `.blob()` territory through the client and feeds the result to an
 * `<a download>` click — the contents never touch a React state value,
 * so they can never end up rendered.
 *
 * `asBlob` below is a finding for WP06's handover, not a bug fixed in
 * `api-mock/**` (not this WP's owned_files): the stand-in's
 * `mockRequest` ignores `responseType` entirely and always resolves with
 * the typed JSON object, so in mock mode (`NEXT_PUBLIC_API_MOCK=1`, the
 * default for `npm run dev`) this call never actually receives a `Blob`
 * the way the real transport's `response.blob()` does. Passing a plain
 * object straight to `URL.createObjectURL` throws in a real browser, so
 * this component builds its own `Blob` when the response isn't already
 * one, which also makes the mock-mode path exercised by this file's own
 * tests.
 */
function asBlob(response: unknown): Blob {
  if (response instanceof Blob) return response;
  return new Blob([JSON.stringify(response)], { type: "application/json" });
}

function filenameFor(now: Date): string {
  const date = now.toISOString().slice(0, 10);
  return `techlatam-my-data-${date}.json`;
}

function triggerDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

/**
 * The download button and its progress and error notes. It renders into the Download card's flex-wrap box (the
 * heading and sentence are the card's, in `privacy-center-view.tsx`), so the notes take a whole line (`basis-full`).
 * While the request runs the button is `aria-disabled`, not `disabled`, so it keeps keyboard focus; a second
 * click is ignored.
 */
export function ExportMyData({ locale }: { readonly locale: Locale }): ReactElement {
  const mutation: UseMutationResult<Blob, Error, void> = useMutation({
    mutationFn: async () => {
      const response: unknown = await apiClient.request("/v1/me/export", "get", { responseType: "blob" });
      return asBlob(response);
    },
    onSuccess: (blob) => {
      triggerDownload(blob, filenameFor(new Date()));
    },
  });

  return (
    <>
      <button
        type="button"
        data-testid="export-download-button"
        aria-disabled={mutation.isPending || undefined}
        onClick={() => {
          if (mutation.isPending) return;
          mutation.reset();
          mutation.mutate();
        }}
        className={PAGE_SECONDARY_BUTTON}
      >
        {mutation.isPending
          ? t(locale, "settings", "settings.export.loading")
          : t(locale, "settings", "settings.export.button")}
      </button>
      {mutation.isPending && (
        <p role="status" aria-live="polite" className="m-0 basis-full text-sm text-muted">
          {t(locale, "settings", "settings.export.loading")}
        </p>
      )}
      {mutation.isError && (
        <div
          role="alert"
          className="basis-full rounded-[10px] border border-danger bg-danger-soft p-3 text-sm text-danger"
        >
          <p className="m-0 font-semibold">{t(locale, "settings", "settings.export.errorHeading")}</p>
          <p className="m-0">{t(locale, "settings", "settings.export.errorBody")}</p>
        </div>
      )}
    </>
  );
}
