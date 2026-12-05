"use client";

import * as TabsPrimitive from "@radix-ui/react-tabs";
import type { ComponentPropsWithoutRef, ReactElement } from "react";
import { createContext, useContext } from "react";

import { cn } from "./cn";

/**
 * Tabs on Radix's primitive: roving tabindex and arrow-key navigation come from Radix, and the active tab is
 * announced through `aria-selected` on the `tab` role. Three looks, all from the designs:
 * - `pills` (default): Today.dc.html `role=tablist`, round pills, active = `ink` fill with `bg` text;
 * - `segmented`: Applications.dc.html List/Board switch, `panel` group, active = `surface` with a 1 px shadow;
 * - `segmentedFill`: TokenShown.dc.html assistant tabs, the same group with equal-width segments.
 * `TabsList` sets the variant for its triggers, so a trigger never repeats it.
 */
export type TabsVariant = "pills" | "segmented" | "segmentedFill";

const VariantContext = createContext<TabsVariant>("pills");

export const TabsRoot = TabsPrimitive.Root;

const LIST = new Map<TabsVariant, string>([
  ["pills", "flex flex-wrap items-center gap-2"],
  ["segmented", "inline-flex gap-0.5 rounded-[12px] border border-border bg-panel p-1"],
  ["segmentedFill", "flex flex-wrap gap-1 rounded-[12px] border border-border bg-panel p-1"],
]);

// min-h-11: the design draws these 36 to 40 px high; every button is built at 44 (maintainer, 2026-12-04).
const TRIGGER_BASE = cn(
  "inline-flex min-h-11 cursor-pointer items-center whitespace-nowrap font-semibold",
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text",
);

const ACTIVE_SEGMENT =
  "data-[state=active]:bg-surface data-[state=active]:text-text data-[state=active]:shadow-[0_1px_2px_0] data-[state=active]:shadow-inverse/12";

const TRIGGER = new Map<TabsVariant, string>([
  [
    "pills",
    cn(
      "box-border rounded-full border border-border bg-surface px-4 py-2 text-sm text-text",
      "data-[state=active]:border-text data-[state=active]:bg-text data-[state=active]:text-bg",
    ),
  ],
  ["segmented", cn("rounded-lg border-0 bg-transparent px-3 text-sm text-muted", ACTIVE_SEGMENT)],
  [
    "segmentedFill",
    cn(
      "min-w-0 flex-auto justify-center rounded-lg border-0 bg-transparent px-2 py-1.5 text-[13px] text-muted",
      ACTIVE_SEGMENT,
    ),
  ],
]);

export function TabsList({
  className,
  variant = "pills",
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof TabsPrimitive.List> & { variant?: TabsVariant }>): ReactElement {
  return (
    <VariantContext.Provider value={variant}>
      <TabsPrimitive.List className={cn(LIST.get(variant), className)} {...props} />
    </VariantContext.Provider>
  );
}

export function TabsTrigger({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>>): ReactElement {
  const variant = useContext(VariantContext);
  return <TabsPrimitive.Trigger className={cn(TRIGGER_BASE, TRIGGER.get(variant), className)} {...props} />;
}

export function TabsContent({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof TabsPrimitive.Content>>): ReactElement {
  return <TabsPrimitive.Content className={cn("pt-4", className)} {...props} />;
}
