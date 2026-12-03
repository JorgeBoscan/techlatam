// `text-white` compiles to zero rules because the default palette is reset,
// so this button silently keeps the inherited foreground colour.
export function Cta(): string {
  return "inline-flex bg-accent text-white hover:bg-gray-200";
}
