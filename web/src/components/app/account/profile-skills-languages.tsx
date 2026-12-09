"use client";

import type { ReactElement } from "react";
import { useEffect, useRef, useState } from "react";

import type { SkillRow } from "@/app/[locale]/(app)/profile/profile-form-state";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

const SKILL_LEVELS = ["beginner", "intermediate", "advanced", "expert"] as const;

/** The translated word for a skill level; a level the form does not know is shown as stored. */
function levelLabel(locale: Locale, level: string): string {
  switch (level) {
    case "beginner":
      return t(locale, "settings", "profile.fields.skills.levels.beginner");
    case "intermediate":
      return t(locale, "settings", "profile.fields.skills.levels.intermediate");
    case "advanced":
      return t(locale, "settings", "profile.fields.skills.levels.advanced");
    case "expert":
      return t(locale, "settings", "profile.fields.skills.levels.expert");
    default:
      return level;
  }
}
const SMALL_BUTTON =
  "inline-flex min-h-11 items-center justify-center gap-2 whitespace-nowrap rounded-[8px] border border-border " +
  "bg-surface px-3.5 py-[9px] text-sm font-semibold text-text focus-visible:outline-2 focus-visible:outline-offset-2 " +
  "focus-visible:outline-accent-text";

/**
 * One skill as `Profile.dc.html` draws it: name, "[N] years", a level chip and "Remove", in the grid
 * `minmax(0, 1fr) 88px 104px 76px` with a `line` rule under it.
 */
function SkillLine({
  locale,
  row,
  onRemove,
}: {
  readonly locale: Locale;
  readonly row: SkillRow;
  readonly onRemove: () => void;
}): ReactElement {
  return (
    <div
      data-testid="profile-skill-row"
      className="grid grid-cols-[minmax(0,1fr)_auto_auto_auto] items-center gap-2 border-b border-border py-2.5 min-[641px]:grid-cols-[minmax(0,1fr)_88px_104px_76px]"
    >
      {/* v0-31: the name takes what the other columns leave (on a phone they fit their content) and wraps, never cut. */}
      <span className="min-w-0 font-medium [overflow-wrap:anywhere] text-text">{row.name}</span>
      <span className="text-[13px] text-muted">
        {row.years === undefined ? "" : t(locale, "onboarding", "profilePage.skillYears", { years: row.years })}
      </span>
      <span className="justify-self-center">
        {row.level !== "" && (
          <span className="inline-flex items-center gap-1.5 rounded-full bg-chip px-2.5 py-1 text-xs font-medium text-muted">
            {levelLabel(locale, row.level)}
          </span>
        )}
      </span>
      <button
        type="button"
        data-skill-remove=""
        onClick={onRemove}
        aria-label={t(locale, "onboarding", "profilePage.skillRemoveLabel", { name: row.name })}
        className="min-h-11 min-w-11 justify-self-end border-none bg-transparent p-0 text-sm text-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text"
      >
        {t(locale, "onboarding", "profilePage.skillRemove")}
      </button>
    </div>
  );
}

/**
 * The row "+ Add skill" opens. The design shows only the button, so this is built from the design system's own
 * controls (FR-015); it wraps, because the design's grid leaves a phone's name column about 30 px wide.
 */
function AddSkillRow({
  locale,
  onAdd,
  onCancel,
}: {
  readonly locale: Locale;
  readonly onAdd: (row: SkillRow) => void;
  readonly onCancel: () => void;
}): ReactElement {
  const [name, setName] = useState("");
  const [years, setYears] = useState("");
  const [level, setLevel] = useState("");
  function add(): void {
    if (name.trim() === "") return;
    onAdd({ name: name.trim(), years: years === "" ? undefined : Number(years), level });
  }
  return (
    <div data-skill-add-row="" className="flex flex-wrap items-center gap-2 pt-2">
      <Input
        aria-label={t(locale, "onboarding", "profilePage.skillName")}
        placeholder={t(locale, "onboarding", "profilePage.skillName")}
        value={name}
        maxLength={100}
        onChange={(event) => {
          setName(event.target.value);
        }}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            event.preventDefault();
            add();
          }
        }}
        className="min-w-[140px] flex-1"
      />
      <Input
        type="number"
        min={0}
        max={60}
        aria-label={t(locale, "onboarding", "profilePage.skillYearsLabel")}
        placeholder={t(locale, "onboarding", "profilePage.skillYearsLabel")}
        value={years}
        onChange={(event) => {
          setYears(event.target.value);
        }}
        className="w-24"
      />
      <Select
        aria-label={t(locale, "onboarding", "profilePage.skillLevel")}
        value={level}
        onChange={(event) => {
          setLevel(event.target.value);
        }}
        className="w-40"
      >
        <option value="">{t(locale, "onboarding", "profilePage.skillNoLevel")}</option>
        {SKILL_LEVELS.map((option) => (
          <option key={option} value={option}>
            {levelLabel(locale, option)}
          </option>
        ))}
      </Select>
      <button type="button" onClick={add} className={SMALL_BUTTON}>
        {t(locale, "onboarding", "profilePage.skillCommit")}
      </button>
      <button type="button" onClick={onCancel} className={SMALL_BUTTON}>
        {t(locale, "onboarding", "profilePage.pasteCancel")}
      </button>
    </div>
  );
}

/** The skills grid of the Profile page: a "Skills" title, the rows, and "+ Add skill". */
export function SkillsGrid({
  locale,
  value,
  onChange,
}: {
  readonly locale: Locale;
  readonly value: readonly SkillRow[];
  readonly onChange: (next: SkillRow[]) => void;
}): ReactElement {
  const [adding, setAdding] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  // The row that held the keyboard is gone, so focus moves on (WCAG 2.4.3): to the Remove of the row that took its
  // place, or, when it was the last, to "+ Add skill" (or the open add row's first field).
  const removedAt = useRef<number | undefined>(undefined);
  useEffect(() => {
    const index = removedAt.current;
    if (index === undefined) return;
    removedAt.current = undefined;
    const next = container.current?.querySelectorAll<HTMLElement>("[data-skill-remove]").item(index);
    (next ?? container.current?.querySelector<HTMLElement>("[data-skill-add], [data-skill-add-row] input"))?.focus();
  }, [value]);
  return (
    <div ref={container} className="flex flex-col gap-1">
      <strong className="text-sm text-text">{t(locale, "onboarding", "profile.skillsLabel")}</strong>
      {value.map((row, index) => (
        <SkillLine
          key={`${row.name}-${String(index)}`}
          locale={locale}
          row={row}
          onRemove={() => {
            removedAt.current = index;
            onChange(value.filter((_, i) => i !== index));
          }}
        />
      ))}
      {adding ? (
        <AddSkillRow
          locale={locale}
          onAdd={(row) => {
            onChange([...value, row]);
            setAdding(false);
          }}
          onCancel={() => {
            setAdding(false);
          }}
        />
      ) : (
        <div className="pt-2">
          <button
            type="button"
            data-skill-add=""
            onClick={() => {
              setAdding(true);
            }}
            className={SMALL_BUTTON}
          >
            {t(locale, "onboarding", "profilePage.skillAdd")}
          </button>
        </div>
      )}
    </div>
  );
}
