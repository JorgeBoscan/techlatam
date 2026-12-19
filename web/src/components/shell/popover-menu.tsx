"use client";

import { useEffect, useRef, useState } from "react";

const ITEM_SELECTOR = '[role="option"],[role="menuitem"]';

export interface PopoverMenuProps {
  /** The design's markup: `listbox` for the language list, `menu` for the account menu. */
  readonly role: "listbox" | "menu";
  /** The button's `aria-label`; leave it out when the name comes from the button's own content. */
  readonly triggerLabel?: string;
  readonly panelLabel: string;
  readonly triggerClassName: string;
  /** `data-*` attributes on the trigger button: a hook for tests to find it without relying on its popup role. */
  readonly triggerData?: Readonly<Record<`data-${string}`, string>>;
  readonly panelClassName: string;
  readonly triggerContent: React.ReactNode;
  readonly children: (close: () => void) => React.ReactNode;
}

function items(panel: HTMLElement | null): HTMLElement[] {
  return panel === null ? [] : Array.from(panel.querySelectorAll<HTMLElement>(ITEM_SELECTOR));
}

function moveFocus(panel: HTMLElement | null, key: string): void {
  const all = items(panel);
  const at = all.indexOf(document.activeElement as HTMLElement);
  const next: Record<string, number> = {
    ArrowDown: (at + 1) % all.length,
    ArrowUp: (at - 1 + all.length) % all.length,
    Home: 0,
    End: all.length - 1,
  };
  // eslint-disable-next-line security/detect-object-injection -- key is one of the four literal keys matched by the caller.
  all[next[key] ?? 0]?.focus();
}

/**
 * A button that opens a panel under it (docs/design: the language listbox and
 * the account menu). Built here rather than on Radix's dropdown because the
 * design's markup is `aria-haspopup="listbox"` + `role="listbox"` with
 * `role="option"` rows, which Radix's menu does not produce.
 *
 * Keyboard (WAI-ARIA authoring practices): Enter/Space/ArrowDown on the
 * trigger opens it and focuses the selected (else the first) row; arrows,
 * Home and End move between rows; Escape closes and returns focus to the
 * trigger; Tab or a click elsewhere closes it.
 */
export function PopoverMenu(props: Readonly<PopoverMenuProps>): React.ReactElement {
  const { role, triggerLabel, panelLabel, triggerClassName, triggerData, panelClassName, triggerContent, children } =
    props;
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    const all = items(panelRef.current);
    (all.find((item) => item.getAttribute("aria-selected") === "true") ?? all[0])?.focus();
    const onPointerDown = (event: PointerEvent): void => {
      if (!rootRef.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
    };
  }, [open]);

  function close(): void {
    setOpen(false);
    triggerRef.current?.focus();
  }

  function onKeyDown(event: React.KeyboardEvent): void {
    if (!open) {
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      close();
    } else if (["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) {
      event.preventDefault();
      moveFocus(panelRef.current, event.key);
    } else if (event.key === "Tab") {
      setOpen(false);
    }
  }

  return (
    <div ref={rootRef} className="relative" onKeyDown={onKeyDown}>
      <button
        ref={triggerRef}
        type="button"
        aria-haspopup={role}
        aria-expanded={open}
        aria-label={triggerLabel}
        className={triggerClassName}
        {...triggerData}
        onClick={() => {
          setOpen((was) => !was);
        }}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown" && !open) {
            event.preventDefault();
            setOpen(true);
          }
        }}
      >
        {triggerContent}
      </button>
      {open && (
        <div ref={panelRef} role={role} aria-label={panelLabel} className={panelClassName}>
          {children(close)}
        </div>
      )}
    </div>
  );
}
