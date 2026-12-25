/** One code point, upper-cased only when that stays one character ("ß" does not become "SS"). */
function upperOne(c: string): string {
  const upper = c.toUpperCase();
  return Array.from(upper).length === 1 ? upper : c;
}

/**
 * The avatar's initials (docs/design/pages/Today.dc.html shows two): the first character of the first word of the
 * name, plus the first character of the last word when there are two or more. A name without spaces (CJK) gives its
 * first character. No name: the email's first letter, as before the name existed. Works per code point, never half of a
 * surrogate pair. One function for the menu and the pre-paint hint.
 */
export function initialsOf(name: string | undefined, email: string | undefined): string {
  const head = (w: string | undefined): string => Array.from(w ?? "")[0] ?? "";
  const words = (name ?? "").split(/\s+/u).filter((w) => w !== "");
  const first = head(words[0]);
  if (first === "") return upperOne(head((email ?? "").trim()));
  return upperOne(first) + (words.length > 1 ? upperOne(head(words.at(-1))) : "");
}
