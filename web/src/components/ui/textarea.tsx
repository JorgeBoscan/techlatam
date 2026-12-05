import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";
import { CONTROL_CLASSES, useFieldControlProps } from "./field";

/** A native `<textarea>`, wired the same way as `Input`. */
export function Textarea({ className, id, ...props }: Readonly<ComponentPropsWithoutRef<"textarea">>): ReactElement {
  const fieldProps = useFieldControlProps(id);
  return <textarea className={cn(CONTROL_CLASSES, className)} {...fieldProps} {...props} />;
}
