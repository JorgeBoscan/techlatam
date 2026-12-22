/** A pill link (CountryRole.dc.html, Country.dc.html): 1 px `line` border, 14 px text, 44 px tall. */
export function ChipLink({
  href,
  children,
}: {
  readonly href: string;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <a
      href={href}
      className="box-border inline-flex min-h-11 min-w-11 items-center justify-center rounded-full border border-border px-3.5 py-2 text-[14px] text-text no-underline"
    >
      {children}
    </a>
  );
}
