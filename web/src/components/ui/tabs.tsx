"use client";

import * as TabsPrimitive from "@radix-ui/react-tabs";
import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";

/**
 * Tabs on Radix's primitive: roving tabindex and arrow-key navigation
 * come from Radix, and the active tab is announced through
 * `aria-selected` on the (already correctly rendered) `tab` role.
 */
export const TabsRoot = TabsPrimitive.Root;

export function TabsList({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof TabsPrimitive.List>>): ReactElement {
  return <TabsPrimitive.List className={cn("flex gap-2 border-b border-border", className)} {...props} />;
}

export function TabsTrigger({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>>): ReactElement {
  return (
    <TabsPrimitive.Trigger
      className={cn(
        "min-h-11 border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted",
        "data-[state=active]:border-accent data-[state=active]:text-text",
        "focus-visible:outline-2 focus-visible:outline-accent",
        className,
      )}
      {...props}
    />
  );
}

export function TabsContent({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof TabsPrimitive.Content>>): ReactElement {
  return <TabsPrimitive.Content className={cn("pt-4", className)} {...props} />;
}
