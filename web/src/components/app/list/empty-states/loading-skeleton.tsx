import type { ReactElement } from "react";

import { cn } from "@/components/ui/cn";

/** One skeleton card (Today.dc.html): `line` border, 16 px padding, four `panel` bars at 45 / 30 / 85 / 60 %. Radius 12 on desktop, 16 on phone. */
export function SkeletonCard({ phone = false }: { readonly phone?: boolean }): ReactElement {
  return (
    <div
      aria-hidden="true"
      className={cn("flex flex-col gap-2.5 border border-border p-4", phone ? "rounded-2xl" : "rounded-xl")}
    >
      <span className="block h-3.5 w-[45%] rounded-md bg-panel" />
      <span className="block h-2.5 w-[30%] rounded-md bg-panel" />
      <span className="block h-2.5 w-[85%] rounded-md bg-panel" />
      <span className="block h-2.5 w-[60%] rounded-md bg-panel" />
    </div>
  );
}

/** TodayEmpty.dc.html "State: loading": three skeleton cards; the list's own live region announces it. */
export function LoadingSkeleton({ phone = false }: { readonly phone?: boolean }): ReactElement {
  return (
    <div className={cn("flex flex-col", phone ? "gap-3.5" : "gap-4")}>
      {[0, 1, 2].map((index) => (
        <SkeletonCard key={index} phone={phone} />
      ))}
    </div>
  );
}
