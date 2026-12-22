import { describe, expect, it } from "vitest";

import schema from "../../../schemas/countries.v1.json";
import { COUNTRY_REQUIRED, EMPLOYMENT_ALLOWED, ROOT_REQUIRED, WORK_MODE_ALLOWED } from "./validate";
import { ROLE_ALLOWED, ROLE_KEY_RE, ROLE_REQUIRED } from "./validate-roles";

// Review cycle 1, finding 9 (carried): validate.ts hand-reimplements
// web/schemas/countries.v1.json (deliberately — see that file's header
// comment) with nothing pinning the two together. This pins the key
// sets most likely to drift: a field added to the schema but not here
// would validate the fixture permissively instead of failing the build.

describe("validate.ts stays pinned to countries.v1.json", () => {
  it("the top-level required fields match", () => {
    expect(new Set(schema.required)).toEqual(new Set(ROOT_REQUIRED));
  });

  it("the country object's required fields match", () => {
    expect(new Set(schema.$defs.country.required)).toEqual(new Set(COUNTRY_REQUIRED));
  });

  it("the by_work_mode and employment_split key sets match", () => {
    expect(new Set(Object.keys(schema.$defs.country.properties.by_work_mode.properties))).toEqual(
      new Set(WORK_MODE_ALLOWED),
    );
    expect(new Set(Object.keys(schema.$defs.country.properties.employment_split.properties))).toEqual(
      new Set(EMPLOYMENT_ALLOWED),
    );
  });

  it("the job-type (role) object's required and allowed fields, and the key pattern, match", () => {
    expect(new Set(schema.$defs.role.required)).toEqual(new Set(ROLE_REQUIRED));
    expect(new Set(Object.keys(schema.$defs.role.properties))).toEqual(new Set(ROLE_ALLOWED));
    expect(schema.$defs.roleKey.pattern).toBe(ROLE_KEY_RE.source);
  });
});
