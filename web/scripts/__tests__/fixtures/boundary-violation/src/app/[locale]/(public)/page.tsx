// Proves the public/signed-in import boundary fires (C-004) — see
// eslint-rules.test.ts. A public-tree file reaching the job query hook
// must fail lint.
import { useJobQuery } from "../../../lib/queries/jobs";

export default function Page(): React.ReactElement {
  const job = useJobQuery();
  return <div>{job.data}</div>;
}
