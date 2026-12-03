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
export const DialogTitle = DialogPrimitive.Title;
export const DialogDescription = DialogPrimitive.Description;

interface DialogContentProps extends ComponentPropsWithoutRef<typeof DialogPrimitive.Content> {
  /**
   * When `false`, the dialog refuses to close on an outside click or
   * focus leaving it, while Escape still closes it (ARCHITECTURE: a
   * secret-reveal dialog like WP17's token dialog must not be dismissed
   * by accident, but must stay keyboard-escapable). Defaults to `true`.
   */
  dismissible?: boolean | undefined;
}

/**
 * The dialog panel. Full screen below the 640 px breakpoint the design
 * uses, a centred panel above it (ARCHITECTURE §12) — built in here so no
 * caller has to remember it.
 */
export function DialogContent({
  className,
  dismissible = true,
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
      <DialogPrimitive.Overlay className="fixed inset-0 z-40 bg-inverse/50" />
      <DialogPrimitive.Content
        className={cn(
          "fixed inset-0 z-50 flex h-full w-full flex-col overflow-y-auto bg-surface p-6",
          "sm:inset-auto sm:top-1/2 sm:left-1/2 sm:h-auto sm:max-h-[85vh] sm:w-full sm:max-w-md",
          "sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-[18px] sm:border sm:border-border",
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
