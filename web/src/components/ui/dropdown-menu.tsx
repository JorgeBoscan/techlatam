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
        className={cn("z-50 min-w-40 rounded-[12px] border border-border bg-surface p-1", className)}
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
        "min-h-11 cursor-pointer rounded-[8px] px-3 py-2 text-sm text-text outline-none",
        "data-[highlighted]:bg-chip data-[disabled]:cursor-default data-[disabled]:text-muted",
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
