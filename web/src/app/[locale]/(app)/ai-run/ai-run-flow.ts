"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { aiRunKeys, useReadCv, useStartRun } from "@/lib/queries/ai-run";

import { refusalOf, type StateCard } from "./ai-run-state";
import type { FileProblem } from "./ai-run-upload";

/** What this visit's own requests left behind: a card to show, a message under the file, or a plain failure. */
export interface Outcome {
  card?: StateCard;
  file?: FileProblem;
  other?: boolean;
}

/**
 * Running the month's ranking: read the CV if one was chosen, then start the run. The server decides every refusal; this
 * only keeps what it said (`outcome`) until the person tries again. The contact details in the CV's answer never get
 * here: `useReadCv` puts them in the device's store and resolves with nothing.
 */
export function useRunFlow(): {
  outcome: Outcome;
  clear: () => void;
  busy: boolean;
  rankingId: string | undefined;
  run: (file: File | undefined) => Promise<void>;
} {
  const [outcome, setOutcome] = useState<Outcome>({});
  const queryClient = useQueryClient();
  const readCv = useReadCv();
  const start = useStartRun();

  async function run(file: File | undefined): Promise<void> {
    setOutcome({});
    try {
      if (file) await readCv.mutateAsync(file);
      await start.mutateAsync();
    } catch (error) {
      const refusal = refusalOf(error);
      if (refusal.kind === "card") {
        setOutcome({ card: refusal.card });
        // A refusal for the gate or the cap carries no numbers: read the state again for what is missing and until when.
        if (refusal.card === "notYet" || refusal.card === "tryTomorrow") {
          void queryClient.invalidateQueries({ queryKey: aiRunKeys.state() });
        }
      } else if (refusal.kind === "file") setOutcome({ file: refusal.error });
      else setOutcome({ other: true });
    }
  }

  return {
    outcome,
    clear: () => {
      setOutcome({});
    },
    busy: readCv.isPending || start.isPending,
    rankingId: start.data,
    run,
  };
}
