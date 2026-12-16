"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { aiRunKeys, useReadCv, useStartRun } from "@/lib/queries/ai-run";

import { refusalOf, type RunPhase, type StateCard } from "./ai-run-state";
import type { FileProblem } from "./ai-run-upload";

/** What this visit's own requests left behind: a card to show, a message under the file, or a plain failure. */
export interface Outcome {
  card?: StateCard;
  file?: FileProblem;
  other?: boolean;
}

/** What a failed request leaves on the page: the card it names, a message under the file, or a plain failure. */
function outcomeOf(error: unknown): Outcome {
  const refusal = refusalOf(error);
  if (refusal.kind === "card") return { card: refusal.card };
  return refusal.kind === "file" ? { file: refusal.error } : { other: true };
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
  /** Which of this visit's requests is in flight: the CV read, then the start (the progress tracker's steps). */
  phase: RunPhase | undefined;
  /** The CV the person chose: kept here, above the upload card (which unmounts while the CV is read), until it is read. */
  file: File | undefined;
  setFile: (file: File | undefined) => void;
  rankingId: string | undefined;
  run: (file: File | undefined) => Promise<void>;
} {
  const [outcome, setOutcome] = useState<Outcome>({});
  const [phase, setPhase] = useState<RunPhase | undefined>(undefined);
  const [file, setFile] = useState<File | undefined>(undefined);
  const queryClient = useQueryClient();
  const readCv = useReadCv();
  const start = useStartRun();

  async function run(chosen: File | undefined): Promise<void> {
    setOutcome({});
    try {
      if (chosen) {
        setPhase("reading");
        await readCv.mutateAsync(chosen);
        setFile(undefined); // read: the file is spent; a failed read keeps it, so Run needs no new choice
      }
      setPhase("starting");
      await start.mutateAsync();
    } catch (error) {
      const next = outcomeOf(error);
      setOutcome(next);
      // A refusal for the gate or the cap carries no numbers: read the state again for what is missing and until when.
      if (next.card === "notYet" || next.card === "tryTomorrow") {
        void queryClient.invalidateQueries({ queryKey: aiRunKeys.state() });
      }
    } finally {
      setPhase(undefined);
    }
  }

  return {
    outcome,
    clear: () => {
      setOutcome({});
    },
    busy: readCv.isPending || start.isPending,
    phase,
    file,
    setFile,
    rankingId: start.data,
    run,
  };
}
