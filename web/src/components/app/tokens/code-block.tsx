import type { ReactElement } from "react";

/**
 * The dark code block of the design (ConnectAI/TokenShown/SetupSteps.dc.html `pre`): `ink` fill with `panel` text
 * (16.05:1 light, 16.01:1 dark; both themes invert together, so the block is dark in light mode and light in dark),
 * radius 10, padding 16, mono 13 px / 1.5, scrolls sideways instead of widening the page.
 *
 * No syntax highlighting (a highlighter is a third-party script, which the strict CSP forbids) and no per-block copy
 * button (the design draws none; the one copy button is the token's, see `token-copy.tsx`). The block is focusable so
 * a keyboard user can scroll it. The text is a prop rendered as text, never logged or stored here.
 */
export function CodeBlock({ code, testId }: { readonly code: string; readonly testId: string }): ReactElement {
  return (
    <pre
      data-testid={testId}
      tabIndex={0}
      className="m-0 overflow-x-auto rounded-[10px] bg-text p-4 font-mono text-[13px] leading-normal text-panel"
    >
      <code>{code}</code>
    </pre>
  );
}
