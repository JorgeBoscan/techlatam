/**
 * Stubs `navigator.clipboard` for a test without spreading `navigator`
 * (a class instance — spreading it loses its prototype, which
 * `@typescript-eslint/no-misused-spread` flags). Shared by
 * `create-dialog.test.tsx` and `setup-steps.test.tsx` so there is one
 * copy of this stand-in, not two that could drift.
 */
export function stubClipboard(writeText: (text: string) => Promise<void>): () => void {
  const original = Object.getOwnPropertyDescriptor(navigator, "clipboard");
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
  return () => {
    if (original) Object.defineProperty(navigator, "clipboard", original);
  };
}
