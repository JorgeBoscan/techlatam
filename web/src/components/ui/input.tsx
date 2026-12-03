import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";
import { useFieldControlProps } from "./field";

/**
 * A native `<input>`. The area rules want native platform behaviour
 * where it exists, and a native input is keyboard- and screen-reader-
 * correct for free. When rendered inside a `Field`, it picks up the
 * right `id`/`aria-describedby`/`aria-invalid` automatically.
 */
export function Input({ className, id, ...props }: Readonly<ComponentPropsWithoutRef<"input">>): ReactElement {
  const fieldProps = useFieldControlProps(id);
  return (
    <input
      className={cn(
        "min-h-11 w-full rounded-[8px] border border-border bg-surface px-3 py-2 text-sm text-text",
        "placeholder:text-muted focus-visible:outline-2 focus-visible:outline-accent",
        "aria-[invalid=true]:border-danger",
        className,
      )}
      {...fieldProps}
      {...props}
    />
  );
}
