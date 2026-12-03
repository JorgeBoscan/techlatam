// This component deliberately avoids dangerouslySetInnerHTML (web/AGENTS.md
// "Job text is untrusted ... never use dangerouslySetInnerHTML"); job text
// is rendered as plain text below. A bare mention like this one, with no
// "=" or ":" right after the word, must not trip check-no-dangerous-html.
export default function Page({ title }: { readonly title: string }): React.ReactElement {
  return <p>{title}</p>;
}
