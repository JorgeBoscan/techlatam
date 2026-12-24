const PILL =
  "box-border inline-flex min-h-11 min-w-11 items-center justify-center rounded-full border border-border px-3.5 py-2 text-[14px] text-text";

/**
 * A pill link (CountryRole.dc.html, Country.dc.html): 1 px `line` border, 14 px text, 44 px tall. With no `href` (the
 * build has no such page) it is the same pill as plain text, never a dead link.
 */
export function ChipLink({
  href,
  children,
}: {
  readonly href: string | undefined;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return href === undefined ? (
    <span className={PILL}>{children}</span>
  ) : (
    <a href={href} className={`${PILL} no-underline`}>
      {children}
    </a>
  );
}
