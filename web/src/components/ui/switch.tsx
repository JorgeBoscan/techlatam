"use client";

import * as SwitchPrimitive from "@radix-ui/react-switch";
import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";

/**
 * The bare switch control. A `switch` role toggled by click or keyboard
 * (Space/Enter via Radix), with `aria-checked` exposed automatically.
 * It is unlabelled on its own by design — pair it with a `<label htmlFor>`
 * pointing at its `id`, or compose it through `SwitchRow` (T023), which
 * owns the label/description layout for forms. A bare `aria-label` works
 * too for a standalone control (e.g. in a test).
 */
export function Switch({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof SwitchPrimitive.Root>>): ReactElement {
  return (
    <SwitchPrimitive.Root
      className={cn(
        "relative inline-flex h-7 w-12 shrink-0 cursor-pointer items-center rounded-full border border-border",
        "bg-chip transition-colors data-[state=checked]:bg-accent",
        "focus-visible:outline-2 focus-visible:outline-accent",
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          "block h-5 w-5 translate-x-1 rounded-full bg-surface transition-transform",
          "data-[state=checked]:translate-x-6",
        )}
      />
    </SwitchPrimitive.Root>
  );
}
