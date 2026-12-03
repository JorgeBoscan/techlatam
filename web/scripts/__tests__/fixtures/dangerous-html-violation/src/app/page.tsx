// Deliberately the one real usage, for check-no-dangerous-html's own
// positive control (never served by a real build).
export default function Page({ html }: { readonly html: string }): React.ReactElement {
  return <div dangerouslySetInnerHTML={{ __html: html }} />;
}
