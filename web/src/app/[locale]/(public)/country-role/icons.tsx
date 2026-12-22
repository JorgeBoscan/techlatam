// The three small icons the country by job type page and the country page's role card draw (CountryRole.dc.html,
// Country.dc.html): 24x24 viewBox, stroke `currentColor`, so they follow the theme.
function Svg({
  size,
  strokeWidth,
  className,
  children,
}: {
  readonly size: number;
  readonly strokeWidth: number;
  readonly className?: string;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
      {...(className !== undefined && { className })}
    >
      {children}
    </svg>
  );
}

export function ChevronRightIcon({ className }: { readonly className?: string }): React.ReactElement {
  return (
    <Svg size={14} strokeWidth={2.4} {...(className !== undefined && { className })}>
      <path d="M9 6l6 6-6 6" />
    </Svg>
  );
}

export function ChevronLeftIcon(): React.ReactElement {
  return (
    <Svg size={16} strokeWidth={2.2}>
      <path d="M15 6l-6 6 6 6" />
    </Svg>
  );
}

export function InfoIcon({ className }: { readonly className?: string }): React.ReactElement {
  return (
    <Svg size={20} strokeWidth={2} {...(className !== undefined && { className })}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v5M12 8h.01" />
    </Svg>
  );
}
