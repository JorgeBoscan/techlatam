import { type FocusEvent, type RefObject, useEffect, useRef } from "react";

/**
 * When a poll replaces the element that held focus (a row's button), the browser drops focus on `<body>`. This keeps
 * the last element focused inside the container it is spread on and, after the render that removed it, moves focus to
 * `fallback` (WCAG 2.4.3). Focus the person moved elsewhere is left alone.
 */
export function useFocusFallback(fallback: RefObject<HTMLElement | null>): {
  readonly onFocus: (event: FocusEvent) => void;
  readonly onBlur: (event: FocusEvent) => void;
} {
  const held = useRef<Element | null>(null);
  useEffect(() => {
    // After every render: the held element is gone and nothing else took focus.
    if (held.current?.isConnected === false) {
      held.current = null;
      if (document.activeElement === null || document.activeElement === document.body) fallback.current?.focus();
    }
  });
  return {
    onFocus: (event) => {
      held.current = event.target;
    },
    onBlur: (event) => {
      // Focus going to another element is the person's choice; going nowhere (a removed node) keeps the claim.
      if (event.relatedTarget !== null) held.current = null;
    },
  };
}
