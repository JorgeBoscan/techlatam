import { exampleHealthResponse } from "@/lib/api-client";

export default function Home(): React.ReactElement {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center gap-2 bg-bg p-8 text-text">
      <h1 className="font-display text-2xl">TechLatam</h1>
      <p className="text-muted">Site skeleton — not built yet.</p>
      <p className="text-accent-text text-sm">contract status: {exampleHealthResponse.status}</p>
    </main>
  );
}
