import { describe, expect, it } from "vitest";

import { cvStatisticsUsageFixture } from "@/lib/api-mock/cv-statistics";

import {
  funnelSteps,
  notEnoughPeople,
  orderRoles,
  roleLabel,
  scaleToLargest,
  sortSkills,
  vsAverage,
  wholePercent,
} from "./usage-cv-model";

const world = cvStatisticsUsageFixture(30, null);
const names = (rows: readonly { key: string }[]): string[] => rows.map((r) => r.key);

describe("vs average", () => {
  it("is the row's rate minus the overall rate, in points, and missing when either side is", () => {
    expect(vsAverage(0.38, 0.27)).toBeCloseTo(11, 6);
    expect(vsAverage(0.22, 0.27)).toBeCloseTo(-5, 6);
    expect(vsAverage(undefined, 0.27)).toBeNull();
    expect(vsAverage(0.3, undefined)).toBeNull();
  });

  it("is the difference of the two whole percents the page shows, so equal shown rates give no change", () => {
    expect(wholePercent(0.124)).toBe(12);
    expect(wholePercent(0.116)).toBe(12);
    expect(vsAverage(0.124, 0.116)).toBe(0); // unrounded it would read +0.8 points beside two rates that both show 12%
    expect(vsAverage(0.14, 0.12)).toBe(2);
  });
});

describe("sorting the skills", () => {
  const overall = world.current.interview_rate;
  it("opens on interview rate high to low and reverses it", () => {
    expect(names(sortSkills(world.by_skill, "interview", "desc", overall)).slice(0, 3)).toEqual([
      "Go",
      "Kubernetes",
      "AWS",
    ]);
    expect(names(sortSkills(world.by_skill, "interview", "asc", overall)).slice(0, 2)).toEqual(["PostgreSQL", "React"]);
  });

  it("sorts every column, text by name and numbers by value", () => {
    expect(names(sortSkills(world.by_skill, "key", "asc", overall))[0]).toBe("AWS");
    expect(names(sortSkills(world.by_skill, "key", "desc", overall))[0]).toBe("TypeScript");
    expect(names(sortSkills(world.by_skill, "people", "desc", overall))[0]).toBe("Python");
    expect(names(sortSkills(world.by_skill, "applied", "desc", overall))[0]).toBe("Python");
    expect(names(sortSkills(world.by_skill, "vsAverage", "desc", overall))[0]).toBe("Go");
    expect(names(sortSkills(world.by_skill, "vsAverage", "asc", overall))[0]).toBe("PostgreSQL");
  });

  it("puts a hidden value last in both directions", () => {
    const rows = [
      ...world.by_skill,
      { key: "Hidden", people: 31, applied: { lt: 20 }, hidden_reason: "dominated" as const },
    ];
    for (const key of ["applied", "interview", "vsAverage"] as const) {
      expect(names(sortSkills(rows, key, "desc", overall)).at(-1)).toBe("Hidden");
      expect(names(sortSkills(rows, key, "asc", overall)).at(-1)).toBe("Hidden");
    }
  });
});

describe("the funnel", () => {
  it("measures the interviews and offers against the applications, and draws nothing over a hidden one", () => {
    const [applied, interview, offer] = funnelSteps(world.current);
    expect(applied?.bar).toBe(1);
    expect(interview?.bar).toBeCloseTo(0.27, 2);
    expect(offer?.share).toBeCloseTo(0.06, 2);
    const hidden = funnelSteps({ applied: { lt: 20 }, interview: { lt: 20 }, offer: { lt: 20 } });
    expect(hidden.map((s) => s.bar)).toEqual([0, 0, 0]);
  });
});

describe("roles and the not-enough rule", () => {
  it("names a role from the profile's labels, and falls back to the key", () => {
    expect(roleLabel("en", "engineering|staff")).toEqual({ family: "Engineering", level: "Lead / Staff" });
    expect(roleLabel("en", "robotics|wizard")).toEqual({ family: "robotics", level: "wizard" });
  });

  it("orders by family as the filters list them, then level as the profile lists them, unknown ones last by key", () => {
    const render = [
      "engineering|junior",
      "engineering|mid",
      "engineering|senior",
      "engineering|staff",
      "data|senior",
      "product|senior",
    ];
    expect(orderRoles("en", world.by_role_seniority).map((r) => r.row.key)).toEqual(render);
    const extra = [{ key: "zzz|senior" }, { key: "data|wizard" }, { key: "aaa|mid" }, { key: "design|mid" }];
    const rows = [...extra, ...world.by_role_seniority].map((r) => ({ people: 30, applied: 30, ...r }));
    expect(orderRoles("en", rows).map((r) => r.row.key)).toEqual([
      ...render.slice(0, 5),
      "data|wizard",
      "product|senior",
      "design|mid",
      "aaa|mid",
      "zzz|senior",
    ]);
  });

  it("is not enough when the people are hidden or, defensively, under k", () => {
    expect(notEnoughPeople(world)).toBe(false);
    expect(notEnoughPeople({ ...world, consenting_users: { lt: 20 } })).toBe(true);
    expect(notEnoughPeople({ ...world, consenting_users: 7 })).toBe(true);
  });
});

describe("bar scale", () => {
  it("scales each bar to the largest in its group, so the largest is full width", () => {
    const [big, small] = scaleToLargest([0.34, 0.17]);
    expect(big).toBe(100);
    expect(small).toBeCloseTo(50, 6);
  });

  it("draws no bar for a hidden value and does not count it toward the largest", () => {
    expect(scaleToLargest([undefined, 0.2, 0.1])).toEqual([0, 100, 50]);
    expect(scaleToLargest([undefined, undefined])).toEqual([0, 0]);
  });

  it("leaves the bars empty when every value in the group is 0", () => {
    expect(scaleToLargest([0, 0])).toEqual([0, 0]);
  });
});
