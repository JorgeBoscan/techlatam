import { animate, CheckIcon, Pill, SceneFrame, Struck } from "./scene-ui";
import { chipDelay, type HeroCopy, profileChipDelay, profileChips, SOURCE_CHIPS } from "./scenes";

// Scenes 1 to 3 (Find, Filter, Profile). The job rows are illustrative: they name
// no real job or company (F19), see the hero.json locale files.

const CARD = "rounded-[12px] border border-border bg-surface";
const JOB_ROW = "flex items-center justify-between gap-2.5 border-t border-border pt-2.5";
const JOB_TEXT = "flex min-w-0 flex-col gap-0.5";

export function FindScene({ copy }: { readonly copy: HeroCopy }): React.ReactElement {
  return (
    <SceneFrame justify="end">
      <div className="flex max-w-[420px] flex-wrap justify-center gap-2">
        {SOURCE_CHIPS.map((name, i) => (
          <span
            key={name}
            {...animate(
              "pop",
              chipDelay(i),
              0.4,
              "rounded-lg border border-dashed border-border bg-surface px-[11px] py-[7px] font-mono text-xs text-text",
            )}
          >
            {copy.find.via.replace("{name}", name)}
          </span>
        ))}
      </div>
    </SceneFrame>
  );
}

export function FilterScene({ copy }: { readonly copy: HeroCopy }): React.ReactElement {
  const f = copy.filter;
  return (
    <SceneFrame justify="end">
      <div {...animate("in", 0.2, 0.5, `${CARD} box-border flex w-full max-w-[400px] flex-col gap-2.5 p-3.5`)}>
        <div className="flex items-center gap-2 text-[13px] text-muted">
          {f.eligibleFrom}
          <Pill>{f.country}</Pill>
        </div>
        <div className={JOB_ROW}>
          <div className={JOB_TEXT}>
            <strong className="text-sm">{f.backend.title}</strong>
            <span className="text-xs text-muted">{f.backend.meta}</span>
          </div>
          <Pill delay={0.8}>
            <CheckIcon />
            {f.eligible}
          </Pill>
        </div>
        <div {...animate("dim", 1.9, 0.5, `${JOB_ROW} opacity-40`)}>
          <div className={JOB_TEXT}>
            <Struck delay={1.4} lineClass="bg-text" className="text-sm font-semibold">
              {f.staff.title}
            </Struck>
            <span className="text-xs text-muted">{f.staff.meta}</span>
          </div>
          <Pill tone="chip">{f.usOnly}</Pill>
        </div>
        <div className={JOB_ROW}>
          <div className={JOB_TEXT}>
            <strong className="text-sm">{f.data.title}</strong>
            <span className="text-xs text-muted">{f.data.meta}</span>
          </div>
          <Pill delay={2.4}>
            <CheckIcon />
            {f.localJob}
          </Pill>
        </div>
      </div>
    </SceneFrame>
  );
}

function CvIcon(): React.ReactElement {
  return (
    <svg
      aria-hidden="true"
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
    >
      <path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z" />
      <path d="M14 3v6h6" />
    </svg>
  );
}

function LockIcon(): React.ReactElement {
  return (
    <svg
      aria-hidden="true"
      width="13"
      height="13"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.4"
    >
      <rect x="5" y="11" width="14" height="10" rx="2" />
      <path d="M8 11V8a4 4 0 0 1 8 0v3" />
    </svg>
  );
}

export function ProfileScene({ copy }: { readonly copy: HeroCopy }): React.ReactElement {
  const p = copy.profile;
  return (
    <SceneFrame justify="center">
      <div {...animate("in", 0.1, 0.45, `${CARD} flex flex-col gap-1.5 px-3.5 py-3`)}>
        <span className="inline-flex items-center gap-2 text-sm font-semibold">
          <CvIcon />
          {p.cv}
        </span>
        <Struck delay={0.7} lineClass="bg-muted" className="text-xs text-muted">
          {p.contact}
        </Struck>
      </div>
      <svg
        aria-hidden="true"
        width="20"
        height="20"
        viewBox="0 0 24 24"
        fill="none"
        strokeWidth="2.4"
        strokeLinecap="round"
        {...animate("in", 0.9, 0.35, "stroke-accent")}
      >
        <path d="M12 5v14M6 13l6 6 6-6" />
      </svg>
      <div {...animate("in", 1.05, 0.45, `${CARD} box-border flex w-full max-w-[360px] flex-col gap-2.5 p-3.5`)}>
        <strong className="font-display text-[15px]">{p.yourProfile}</strong>
        <div className="flex flex-wrap gap-1.5">
          {profileChips(copy).map((chip, i) => (
            <Pill key={chip} delay={profileChipDelay(i)}>
              {chip}
            </Pill>
          ))}
        </div>
      </div>
      <span
        {...animate(
          "in",
          2.6,
          0.4,
          "inline-flex items-center gap-1.5 rounded-full bg-surface px-2.5 py-[5px] text-xs font-semibold text-accent-text",
        )}
      >
        <LockIcon />
        {p.onDevice}
      </span>
    </SceneFrame>
  );
}
