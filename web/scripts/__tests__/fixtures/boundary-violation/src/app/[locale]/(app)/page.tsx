// Complementary assertion for the import boundary (C-004) — see
// eslint-rules.test.ts. The identical import from a signed-in path must
// pass lint: without this, a rule matching nothing would still look green.
import { useJobQuery } from "../../../lib/queries/jobs";

export default function Page(): React.ReactElement {
  const job = useJobQuery();
  return <div>{job.data}</div>;
}
