import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";
import { useFieldControlProps } from "./field";

/** A native `<textarea>`, wired the same way as `Input`. */
export function Textarea({ className, id, ...props }: Readonly<ComponentPropsWithoutRef<"textarea">>): ReactElement {
  const fieldProps = useFieldControlProps(id);
  return (
    <textarea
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
