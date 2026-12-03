// Proves the ESLint colour rule fires (FR-054) — see eslint-rules.test.ts.
// A colour literal in a TS string must fail `npm run lint`.
export const colorLiteral = "#ff0000";
