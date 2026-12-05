import type { ReactElement, ReactNode } from "react";

import { cn } from "@/components/ui/cn";

/** The special-state card of TodayEmpty.dc.html: radius 18, `line` border, `surface`, 24 px (16 on phone), a 22 / 700 title. */
export function EmptyCard({
  title,
  body,
  children,
  actions,
  role,
}: {
  readonly title: string;
  readonly body?: string;
  readonly children?: ReactNode;
  readonly actions?: ReactNode;
  readonly role?: "alert";
}): ReactElement {
  return (
    <div role={role} className="flex flex-col rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <div className="flex flex-1 flex-col items-start gap-3">
        <h2 className="m-0 font-display text-[22px] leading-[1.2] font-bold tracking-[-0.01em] text-text">{title}</h2>
        {body && <p className="m-0 text-sm leading-[1.6] text-muted">{body}</p>}
        {children}
        {actions && <div className="mt-auto flex flex-wrap gap-3 pt-2">{actions}</div>}
      </div>
    </div>
  );
}

// 48 px high, radius 12, 15 / 600 (TodayEmpty.dc.html's two button styles).
const ACTION =
  "inline-flex min-h-12 cursor-pointer items-center justify-center gap-2 rounded-xl border px-5 py-[13px] text-[15px] leading-[normal] font-semibold whitespace-nowrap";

export function actionClass(primary: boolean): string {
  return cn(ACTION, primary ? "border-accent bg-accent text-on-accent" : "border-border bg-surface text-text");
}
