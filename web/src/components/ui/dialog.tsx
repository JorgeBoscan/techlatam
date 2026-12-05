"use client";

import * as DialogPrimitive from "@radix-ui/react-dialog";
import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";

/**
 * Dialog built on Radix's primitive (focus trap, Escape-to-close, focus
 * restoration and the body scroll lock all come from Radix — see T022).
 * The composition stays visible (Root/Trigger/Content/Title/Description/
 * Close) rather than collapsing into one component, because later work
 * packages need the parts.
 */
export const DialogRoot = DialogPrimitive.Root;
export const DialogTrigger = DialogPrimitive.Trigger;
export const DialogClose = DialogPrimitive.Close;

/** Title: Space Grotesk 700, 24 px (TokenCreate.dc.html `h2#dlg-title`). */
export function DialogTitle({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof DialogPrimitive.Title>>): ReactElement {
  return (
    <DialogPrimitive.Title
      className={cn("m-0 font-display text-2xl leading-[normal] font-bold tracking-[-0.01em] text-text", className)}
      {...props}
    />
  );
}

/** Body text: 15 px / 1.6, `muted` (14 px on the discard dialog: pass `text-sm`). */
export function DialogDescription({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof DialogPrimitive.Description>>): ReactElement {
  return (
    <DialogPrimitive.Description className={cn("m-0 text-[15px] leading-[1.6] text-muted", className)} {...props} />
  );
}

/** Button row: Cancel (secondary) first, then the primary or danger action (`gap:12px; justify-content:flex-end`). */
export function DialogFooter({ className, ...props }: Readonly<ComponentPropsWithoutRef<"div">>): ReactElement {
  return <div className={cn("flex flex-wrap items-center justify-end gap-3", className)} {...props} />;
}

/** The 44 x 44 close button of the design's dialog header (radius 10, `line` border). */
export function DialogCloseButton({
  className,
  label,
  ...props
}: Readonly<
  Omit<ComponentPropsWithoutRef<typeof DialogPrimitive.Close>, "children" | "aria-label"> & { label: string }
>): ReactElement {
  return (
    <DialogPrimitive.Close
      aria-label={label}
      className={cn(
        "flex size-11 flex-none cursor-pointer items-center justify-center rounded-[10px] border border-border bg-surface text-text",
        "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text",
        className,
      )}
      {...props}
    >
      <svg
        aria-hidden="true"
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2.2}
        strokeLinecap="round"
      >
        <path d="M6 6l12 12M18 6L6 18" />
      </svg>
    </DialogPrimitive.Close>
  );
}

/** Title row: the title left, the close button right (`justify-content:space-between; gap:12px`). */
export function DialogHeader({ className, ...props }: Readonly<ComponentPropsWithoutRef<"div">>): ReactElement {
  return <div className={cn("flex items-center justify-between gap-3", className)} {...props} />;
}

interface DialogContentProps extends ComponentPropsWithoutRef<typeof DialogPrimitive.Content> {
  /**
   * When `false`, the dialog refuses to close on an outside click or
   * focus leaving it, while Escape still closes it (ARCHITECTURE: a
   * secret-reveal dialog like WP17's token dialog must not be dismissed
   * by accident, but must stay keyboard-escapable). Defaults to `true`.
   */
  dismissible?: boolean | undefined;
  /**
   * Panel width on desktop: 480, 520 or 720 px (the three the designs use). When omitted the panel keeps
   * the base `sm:max-w-md` and any width class the caller passes in `className` (WP10 sets the prop).
   */
  maxWidth?: 480 | 520 | 720 | undefined;
}

// `!` so the prop wins over a caller's own `sm:max-w-*` class (`cn` joins, it does not merge); only added when asked.
const MAX_WIDTH = new Map([
  [480, "min-[641px]:max-w-[480px]!"],
  [520, "min-[641px]:max-w-[520px]!"],
  [720, "min-[641px]:max-w-[720px]!"],
]);

/**
 * The dialog panel. Full screen below the 640 px breakpoint the design
 * uses, a centred panel above it (ARCHITECTURE §12) — built in here so no
 * caller has to remember it.
 */
export function DialogContent({
  className,
  dismissible = true,
  maxWidth,
  children,
  ...props
}: Readonly<DialogContentProps>): ReactElement {
  const blockOutsideDismiss = dismissible
    ? {}
    : {
        onPointerDownOutside: (event: Event): void => {
          event.preventDefault();
        },
        onInteractOutside: (event: Event): void => {
          event.preventDefault();
        },
      };

  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="fixed inset-0 z-40 bg-(--color-scrim)" />
      <DialogPrimitive.Content
        className={cn(
          // Phone (<= 640 px): full screen, surface fill, no radius, border or shadow, padding 16.
          "fixed inset-0 z-50 flex h-full w-full flex-col gap-[18px] overflow-y-auto bg-surface p-4 text-text",
          // Desktop: the design's panel, 72 px from the top, 24 px from the sides (`.tl-dlg-wrap` padding).
          "min-[641px]:inset-auto min-[641px]:top-[72px] min-[641px]:left-1/2 min-[641px]:h-auto",
          "min-[641px]:max-h-[calc(100vh-96px)] min-[641px]:w-[calc(100%-48px)] min-[641px]:-translate-x-1/2",
          "min-[641px]:rounded-[18px] min-[641px]:border min-[641px]:border-border min-[641px]:p-7 min-[641px]:shadow-menu",
          maxWidth ? MAX_WIDTH.get(maxWidth) : "sm:max-w-md",
          className,
        )}
        {...props}
        {...blockOutsideDismiss}
      >
        {children}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  );
}
