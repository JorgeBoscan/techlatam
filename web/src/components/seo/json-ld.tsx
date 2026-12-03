// T057 step 2: "serialise, do not template" — `JSON.stringify`, never a
// template string a stray quote or angle bracket in a value could break
// out of. This also deliberately avoids `dangerouslySetInnerHTML`
// (web/AGENTS.md's rule for the one other reason that API exists in
// this codebase, job text): React does not HTML-entity-escape a
// `<script>`/`<style>` element's string *children* (they're the HTML
// spec's "raw text" content model), so passing the serialized JSON as
// `children` reaches the DOM as literal script text with no
// `dangerouslySetInnerHTML` at all. `serializeJsonLd`'s own escape below
// is the part that actually matters for safety: it neutralizes every
// `<` so a value containing a literal `</script>` can never terminate
// the element early, regardless of how the string reaches the DOM.
import type { JsonLdObject } from "./structured-data";

export function serializeJsonLd(data: JsonLdObject): string {
  return JSON.stringify(data).replace(/</g, "\\u003c");
}

export function JsonLd({ data }: { readonly data: JsonLdObject }): React.ReactElement {
  return <script type="application/ld+json">{serializeJsonLd(data)}</script>;
}
