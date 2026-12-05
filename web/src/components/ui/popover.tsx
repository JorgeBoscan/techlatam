"use client";

import * as PopoverPrimitive from "@radix-ui/react-popover";
import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";

/**
 * Popover on Radix's primitive. `collisionPadding` keeps it on screen
 * near a viewport edge at narrow widths (Radix's collision detection
 * does the repositioning).
 */
export const PopoverRoot = PopoverPrimitive.Root;
export const PopoverTrigger = PopoverPrimitive.Trigger;
export const PopoverClose = PopoverPrimitive.Close;
export const PopoverAnchor = PopoverPrimitive.Anchor;

export function PopoverContent({
  className,
  sideOffset = 6,
  collisionPadding = 8,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof PopoverPrimitive.Content>>): ReactElement {
  return (
    <PopoverPrimitive.Portal>
      <PopoverPrimitive.Content
        sideOffset={sideOffset}
        collisionPadding={collisionPadding}
        className={cn(
          "z-50 box-border w-72 rounded-[14px] border border-border bg-surface p-4 text-text shadow-menu",
          className,
        )}
        {...props}
      />
    </PopoverPrimitive.Portal>
  );
}
