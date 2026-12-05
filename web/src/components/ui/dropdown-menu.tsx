"use client";

import * as DropdownMenuPrimitive from "@radix-ui/react-dropdown-menu";
import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";

/**
 * Dropdown menu on Radix's primitive: type-ahead and arrow navigation,
 * Escape-to-close and focus restoration to the trigger all come from
 * Radix. Used by the language menu, theme menu, account menu and the
 * applications board's move action.
 */
export const DropdownMenuRoot = DropdownMenuPrimitive.Root;
export const DropdownMenuTrigger = DropdownMenuPrimitive.Trigger;
export const DropdownMenuLabel = DropdownMenuPrimitive.Label;

export function DropdownMenuContent({
  className,
  sideOffset = 6,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Content>>): ReactElement {
  return (
    <DropdownMenuPrimitive.Portal>
      <DropdownMenuPrimitive.Content
        sideOffset={sideOffset}
        collisionPadding={8}
        className={cn(
          "z-50 box-border min-w-40 rounded-[14px] border border-border bg-surface p-1.5 text-text shadow-menu",
          className,
        )}
        {...props}
      />
    </DropdownMenuPrimitive.Portal>
  );
}

export function DropdownMenuItem({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Item>>): ReactElement {
  return (
    <DropdownMenuPrimitive.Item
      className={cn(
        "flex min-h-11 cursor-pointer items-center justify-between gap-2 rounded-[10px] px-3 text-[15px] font-medium text-text outline-none",
        "data-[highlighted]:bg-chip data-[disabled]:cursor-default data-[disabled]:text-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent-text",
        className,
      )}
      {...props}
    />
  );
}

export function DropdownMenuSeparator({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof DropdownMenuPrimitive.Separator>>): ReactElement {
  return <DropdownMenuPrimitive.Separator className={cn("my-1 h-px bg-border", className)} {...props} />;
}
