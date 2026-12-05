"use client";

import * as DialogPrimitive from "@radix-ui/react-dialog";
import { useRef } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CloseIcon } from "./icons";
import { Wordmark } from "./wordmark";

/** One link in a drawer: 44 px high, radius 10, 15/500; the caller sets the colour (design: the drawer's `role="menuitem"` rows). */
export const DRAWER_LINK_CLASS = "flex min-h-11 items-center rounded-[10px] px-3 text-[15px] font-medium";

/**
 * The phone drawer (docs/design: `role="dialog" aria-modal`, 86% wide, max 340,
 * full height, `surface`, a `line` left border, over a scrim). Radix supplies
 * the focus trap, Escape, focus return to the opener and the body scroll lock;
 * clicking the scrim closes it. The scrim is Radix's overlay (not a second
 * "Close menu" button), so a screen reader finds one close control.
 */
export function ShellDrawer({
  locale,
  open,
  onOpenChange,
  homeHref,
  homeLabel,
  children,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly homeHref: string;
  readonly homeLabel: string;
  readonly children: React.ReactNode;
}): React.ReactElement {
  // Radix returns focus to its own Trigger; this drawer is opened by buttons it
  // does not own (the bar's menu button, the tab bar's Menu tab), so it keeps
  // the element that had focus when it opened and gives focus back to it.
  const opener = useRef<HTMLElement | null>(null);
  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-[100] bg-(--color-scrim)" />
        <DialogPrimitive.Content
          aria-describedby={undefined}
          aria-modal="true"
          onOpenAutoFocus={() => {
            opener.current = document.activeElement as HTMLElement | null;
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            opener.current?.focus();
          }}
          className="fixed inset-y-0 right-0 z-[100] flex h-full w-[86%] max-w-[340px] flex-col gap-1 overflow-y-auto border-l border-border bg-surface p-3"
        >
          <DialogPrimitive.Title className="sr-only">{t(locale, "nav", "header.menuLabel")}</DialogPrimitive.Title>
          <div className="flex items-center justify-between px-1 pt-1 pb-2">
            <Wordmark href={homeHref} label={homeLabel} />
            <DialogPrimitive.Close
              aria-label={t(locale, "nav", "header.closeMenu")}
              className="flex h-11 w-11 flex-none items-center justify-center rounded-[10px] border border-border bg-surface text-text"
            >
              <CloseIcon />
            </DialogPrimitive.Close>
          </div>
          {children}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}
