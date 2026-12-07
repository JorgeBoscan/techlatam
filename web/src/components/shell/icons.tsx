// The shell's icons, drawn exactly as the design source draws them
// (docs/design/pages/*.dc.html header and tab bar): 24x24 viewBox, stroke
// `currentColor` so they follow the theme, never a colour literal.
interface IconProps {
  readonly size: number;
  readonly strokeWidth?: number;
  readonly className?: string;
  readonly children: React.ReactNode;
}

function Icon({ size, strokeWidth = 2, className, children }: IconProps): React.ReactElement {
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

export function ChevronDownIcon({ className }: { readonly className?: string }): React.ReactElement {
  return (
    <Icon size={14} strokeWidth={2.4} {...(className !== undefined && { className })}>
      <path d="M6 9l6 6 6-6" />
    </Icon>
  );
}

export function CheckIcon({ className }: { readonly className?: string }): React.ReactElement {
  return (
    <Icon size={16} strokeWidth={2.6} {...(className !== undefined && { className })}>
      <path d="M5 12l5 5 9-10" />
    </Icon>
  );
}

export function MoonIcon(): React.ReactElement {
  return (
    <Icon size={18}>
      <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
    </Icon>
  );
}

export function SunIcon(): React.ReactElement {
  return (
    <Icon size={18}>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
    </Icon>
  );
}

export function MenuIcon({ size = 20 }: { readonly size?: number }): React.ReactElement {
  return (
    <Icon size={size}>
      <path d="M4 7h16M4 12h16M4 17h16" />
    </Icon>
  );
}

export function CloseIcon(): React.ReactElement {
  return (
    <Icon size={18} strokeWidth={2.2}>
      <path d="M6 6l12 12M18 6L6 18" />
    </Icon>
  );
}

export function TodayTabIcon(): React.ReactElement {
  return (
    <Icon size={22}>
      <path d="M4 6h16M4 12h16M4 18h10" />
    </Icon>
  );
}

export function ApplicationsTabIcon(): React.ReactElement {
  return (
    <Icon size={22}>
      <rect x="3" y="4" width="5" height="16" rx="1.5" />
      <rect x="10" y="4" width="5" height="11" rx="1.5" />
      <rect x="17" y="4" width="4" height="7" rx="1.5" />
    </Icon>
  );
}

export function ProfileTabIcon(): React.ReactElement {
  return (
    <Icon size={22}>
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21a8 8 0 0 1 16 0" />
    </Icon>
  );
}

const METHOD_ICON_PATHS = {
  form: ["M6 3h12a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z", "M8 8h8M8 12h8M8 16h5"],
  paste: [
    "M9 2h6a1 1 0 0 1 1 1v2a1 1 0 0 1-1 1H9a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1z",
    "M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2",
  ],
  connect: ["M9 2v6M15 2v6M6 8h12v4a6 6 0 0 1-12 0zM12 18v4"],
  upload: ["M12 16V4M7 9l5-5 5 5M4 16v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"],
} as const;

/** The onboarding profile-setup method icons (18 px, inside the 36 px tile). */
export function MethodIcon({ name }: { readonly name: keyof typeof METHOD_ICON_PATHS }): React.ReactElement {
  return (
    <Icon size={18}>
      {/* eslint-disable-next-line security/detect-object-injection -- name is a key of the fixed METHOD_ICON_PATHS map, typed by the caller; never external input. */}
      {METHOD_ICON_PATHS[name].map((d) => (
        <path key={d} d={d} />
      ))}
    </Icon>
  );
}

export function ConnectTabIcon(): React.ReactElement {
  return (
    <Icon size={22}>
      <path d="M9 7V3M15 7V3M7 7h10v4a5 5 0 0 1-10 0z" />
      <path d="M12 16v5" />
    </Icon>
  );
}
