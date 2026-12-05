/**
 * WCAG 2.5.3 Label in Name (level A), under the maintainer's ruling: a control
 * that shows text has an accessible name that starts with that text, then the
 * purpose ("English — Language"). Speech-control users say what they see.
 */
export function nameWithVisibleText(visibleText: string, purpose: string): string {
  return visibleText === "" ? purpose : `${visibleText} — ${purpose}`;
}
