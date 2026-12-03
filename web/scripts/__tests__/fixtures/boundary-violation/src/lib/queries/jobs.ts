// Stub job query hook for the import-boundary proof (C-004) — see
// eslint-rules.test.ts. Stands in for the real src/lib/queries/ hook that
// WP07/WP08 add later; only the import path matters to the rule.
export function useJobQuery(): { data: string } {
  return { data: "example job title" };
}
