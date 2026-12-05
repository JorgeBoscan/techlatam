import { animate, SceneFrame } from "./scene-ui";
import { type HeroCopy, RANK_SCORES } from "./scenes";

// Scenes 4 and 5 (Rank, Ask). The jobs, companies and scores are examples (F19):
// they name no real job or company, see the hero.json locale files.

const BAR_ROW = "flex items-center gap-2 text-[11px]";

function Bar({
  label,
  width,
  value,
  delay,
}: {
  readonly label: string;
  readonly width: string;
  readonly value: string;
  readonly delay: number;
}): React.ReactElement {
  const fill = animate("x", delay, 0.6, "h-1.5 rounded-[3px] bg-accent");
  return (
    <div className={BAR_ROW}>
      <span className="flex-none basis-[62px] text-muted">{label}</span>
      <div className="h-1.5 flex-auto rounded-[3px] bg-chip">
        <div className={fill.className} style={{ ...fill.style, width }} />
      </div>
      <span className="flex-none basis-[34px] text-right font-semibold">{value}</span>
    </div>
  );
}

function ScoreRing({
  score,
  offset,
  delay,
  label,
}: {
  readonly score: number;
  readonly offset: number;
  readonly delay: number;
  readonly label: string;
}): React.ReactElement {
  const arc = animate("ring", delay, undefined, "stroke-accent");
  return (
    <svg role="img" aria-label={label} width="52" height="52" viewBox="0 0 56 56" className="flex-none">
      <circle cx="28" cy="28" r="24" fill="none" className="stroke-chip" strokeWidth="5" />
      <circle
        cx="28"
        cy="28"
        r="24"
        fill="none"
        strokeWidth="5"
        strokeLinecap="round"
        strokeDasharray="150.8"
        className={arc.className}
        style={{ ...arc.style, strokeDashoffset: offset, transform: "rotate(-90deg)", transformOrigin: "28px 28px" }}
      />
      <text x="28" y="33" textAnchor="middle" fontSize="15" fontWeight="700" className="fill-text">
        {score}
      </text>
    </svg>
  );
}

const ARTICLE = "flex items-start gap-3 rounded-lg border border-border bg-panel p-3";
const ARTICLE_TEXT = "flex min-w-0 flex-auto flex-col gap-1.5";

export function RankScene({ copy }: { readonly copy: HeroCopy }): React.ReactElement {
  const r = copy.rank;
  const scoreLabel = (score: number): string => r.scoreLabel.replace("{score}", String(score));
  return (
    <SceneFrame justify="center">
      <div className="box-border flex w-full max-w-[420px] flex-col gap-2.5 rounded-[12px] border border-border bg-surface p-3.5">
        <div {...animate("in", 0.1, 0.4, "flex items-baseline justify-between gap-2.5")}>
          <span className="font-display text-base font-bold">{r.today}</span>
          <span className="text-xs text-muted">{r.summary}</span>
        </div>
        <article {...animate("in", 0.3, 0.45, ARTICLE)}>
          <div className={ARTICLE_TEXT}>
            <strong className="text-sm">{r.backend.title}</strong>
            <span className="text-xs text-muted">{r.backend.meta}</span>
            <div className="flex flex-col gap-[5px] pt-0.5">
              <Bar label={r.skills} width="80%" value="24/30" delay={1.2} />
              <Bar label={r.seniority} width="100%" value="15/15" delay={1.4} />
            </div>
          </div>
          <ScoreRing {...RANK_SCORES.backend} label={scoreLabel(RANK_SCORES.backend.score)} />
        </article>
        <article {...animate("in", 0.7, 0.45, ARTICLE)}>
          <div className={ARTICLE_TEXT}>
            <strong className="text-sm">{r.lead.title}</strong>
            <span className="text-xs text-muted">{r.lead.meta}</span>
            <span className="text-xs text-muted">{r.missing}</span>
          </div>
          <ScoreRing {...RANK_SCORES.lead} label={scoreLabel(RANK_SCORES.lead.score)} />
        </article>
      </div>
    </SceneFrame>
  );
}

export function AskScene({ copy }: { readonly copy: HeroCopy }): React.ReactElement {
  const a = copy.ask;
  return (
    <SceneFrame justify="center">
      <div className="flex w-full max-w-[420px] flex-col gap-2.5">
        <div
          {...animate(
            "in",
            0.2,
            0.4,
            "max-w-[85%] self-end rounded-[12px] bg-accent px-3.5 py-2.5 text-sm text-on-accent",
          )}
        >
          {a.question}
        </div>
        <div
          {...animate(
            "in",
            1,
            0.4,
            "flex max-w-[92%] flex-col gap-1.5 self-start rounded-[12px] border border-border bg-surface px-3.5 py-3 text-[13px] leading-[1.45]",
          )}
        >
          <span {...animate("in", 1.3, 0.35)}>{a.intro}</span>
          <span {...animate("in", 1.7, 0.35)}>
            1. <strong>{a.backend.title}</strong>
            {a.backend.rest}
          </span>
          <span {...animate("in", 2.1, 0.35)}>
            2. <strong>{a.lead.title}</strong>
            {a.lead.rest}
          </span>
          <span {...animate("in", 2.6, 0.35, "font-mono text-[11px] text-muted")}>{a.source}</span>
        </div>
      </div>
    </SceneFrame>
  );
}
