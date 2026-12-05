import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";
import { CONTROL_CLASSES, useFieldControlProps } from "./field";

/**
 * A native `<input>`. The area rules want native platform behaviour
 * where it exists, and a native input is keyboard- and screen-reader-
 * correct for free. When rendered inside a `Field`, it picks up the
 * right `id`/`aria-describedby`/`aria-invalid` automatically.
 */
export function Input({ className, id, ...props }: Readonly<ComponentPropsWithoutRef<"input">>): ReactElement {
  const fieldProps = useFieldControlProps(id);
  return <input className={cn(CONTROL_CLASSES, className)} {...fieldProps} {...props} />;
}
