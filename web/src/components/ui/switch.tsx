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
 *
 * Settings.dc.html `input#dig` is `role="switch"` drawn 40 x 22. The `::after` grows the touch target to
 * 44 px high without changing the drawn size. Off is `muted` (3:1 against `surface`), on is `accent`.
 */
export function Switch({
  className,
  ...props
}: Readonly<ComponentPropsWithoutRef<typeof SwitchPrimitive.Root>>): ReactElement {
  return (
    <SwitchPrimitive.Root
      className={cn(
        "relative box-border inline-flex h-[22px] w-10 shrink-0 cursor-pointer items-center rounded-full border",
        "border-muted bg-surface data-[state=checked]:border-accent data-[state=checked]:bg-accent",
        "after:absolute after:-inset-x-1 after:-inset-y-[11px] after:content-['']",
        "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text",
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          "block size-4 translate-x-[1px] rounded-full bg-muted",
          "data-[state=checked]:translate-x-[21px] data-[state=checked]:bg-on-accent",
        )}
      />
    </SwitchPrimitive.Root>
  );
}
