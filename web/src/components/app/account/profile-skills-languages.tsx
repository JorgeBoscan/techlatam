"use client";

import type { ReactElement } from "react";

import type { LanguageRow, SkillRow } from "@/app/[locale]/(app)/profile/profile-form-state";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

const SKILL_LEVELS = ["beginner", "intermediate", "advanced", "expert"] as const;
const LANGUAGE_LEVELS = ["A1", "A2", "B1", "B2", "C1", "C2", "native"] as const;

function removeButton(onClick: () => void, label: string): ReactElement {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      className="inline-flex min-h-11 min-w-11 items-center justify-center text-muted hover:text-danger"
    >
      <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} className="size-4">
        <path d="M6 6 18 18M18 6 6 18" strokeLinecap="round" />
      </svg>
    </button>
  );
}

/** One `skills` row editor (T093): name, years, level, and a remove control. */
export function SkillsEditor({
  locale,
  value,
  onChange,
}: {
  readonly locale: Locale;
  readonly value: readonly SkillRow[];
  readonly onChange: (next: SkillRow[]) => void;
}): ReactElement {
  function updateAt(index: number, patch: Partial<SkillRow>): void {
    onChange(value.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  }

  return (
    <div className="flex flex-col gap-2">
      <span className="text-sm font-medium text-text">{t(locale, "settings", "profile.fields.skills.heading")}</span>
      {value.map((row, index) => (
        <div key={index} className="flex flex-wrap items-end gap-2">
          <Input
            aria-label={t(locale, "settings", "profile.fields.skills.nameLabel")}
            value={row.name}
            onChange={(event) => {
              updateAt(index, { name: event.target.value });
            }}
            className="min-w-[140px] flex-1"
          />
          <Input
            type="number"
            min={0}
            aria-label={t(locale, "settings", "profile.fields.skills.yearsLabel")}
            value={row.years ?? ""}
            onChange={(event) => {
              updateAt(index, { years: event.target.value === "" ? undefined : Number(event.target.value) });
            }}
            className="w-24"
          />
          <Select
            aria-label={t(locale, "settings", "profile.fields.skills.levelLabel")}
            value={row.level}
            onChange={(event) => {
              updateAt(index, { level: event.target.value });
            }}
            className="w-40"
          >
            <option value="" />
            {SKILL_LEVELS.map((level) => (
              <option key={level} value={level}>
                {t(locale, "settings", `profile.fields.skills.levels.${level}`)}
              </option>
            ))}
          </Select>
          {removeButton(
            () => {
              onChange(value.filter((_, i) => i !== index));
            },
            t(locale, "settings", "profile.fields.skills.remove", { value: row.name || String(index + 1) }),
          )}
        </div>
      ))}
      <div>
        <button
          type="button"
          onClick={() => {
            onChange([...value, { name: "", years: undefined, level: "" }]);
          }}
          className="min-h-11 rounded-[8px] border border-border px-3 text-sm font-medium text-text"
        >
          {t(locale, "settings", "profile.fields.skills.add")}
        </button>
      </div>
    </div>
  );
}

/** One `languages` row editor (T093): ISO 639-1 code, CEFR level, and a remove control. */
export function LanguagesEditor({
  locale,
  value,
  onChange,
}: {
  readonly locale: Locale;
  readonly value: readonly LanguageRow[];
  readonly onChange: (next: LanguageRow[]) => void;
}): ReactElement {
  function updateAt(index: number, patch: Partial<LanguageRow>): void {
    onChange(value.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  }

  return (
    <div className="flex flex-col gap-2">
      <span className="text-sm font-medium text-text">{t(locale, "settings", "profile.fields.languages.heading")}</span>
      <p className="text-sm text-muted">{t(locale, "settings", "profile.fields.languages.codeHint")}</p>
      {value.map((row, index) => (
        <div key={index} className="flex flex-wrap items-end gap-2">
          <Input
            aria-label={t(locale, "settings", "profile.fields.languages.codeLabel")}
            value={row.code}
            maxLength={2}
            onChange={(event) => {
              updateAt(index, { code: event.target.value.toLowerCase() });
            }}
            className="w-20"
          />
          <Select
            aria-label={t(locale, "settings", "profile.fields.languages.levelLabel")}
            value={row.level}
            onChange={(event) => {
              updateAt(index, { level: event.target.value as LanguageRow["level"] });
            }}
            className="w-40"
          >
            {LANGUAGE_LEVELS.map((level) => (
              <option key={level} value={level}>
                {t(locale, "settings", `profile.fields.languages.levels.${level}`)}
              </option>
            ))}
          </Select>
          {removeButton(
            () => {
              onChange(value.filter((_, i) => i !== index));
            },
            t(locale, "settings", "profile.fields.languages.remove", { value: row.code || String(index + 1) }),
          )}
        </div>
      ))}
      <div>
        <button
          type="button"
          onClick={() => {
            onChange([...value, { code: "", level: "A1" }]);
          }}
          className="min-h-11 rounded-[8px] border border-border px-3 text-sm font-medium text-text"
        >
          {t(locale, "settings", "profile.fields.languages.add")}
        </button>
      </div>
    </div>
  );
}
