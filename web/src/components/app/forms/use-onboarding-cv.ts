"use client";

import type { Dispatch, SetStateAction } from "react";
import { useEffect, useRef, useState } from "react";

import type { FileProblem } from "@/app/[locale]/(app)/ai-run/ai-run-upload";
import type { Contact } from "@/lib/contact-store";
import { type AIRunState, useAIRunState, useGrantConsent, useReadCvDraft } from "@/lib/queries/ai-run";

import { type CvOutcome, type CvStep, initialStep, mergeCvIntoForm, outcomeOf } from "./onboarding-cv-state";
import { type Profile, type ProfileFormValues, profileToForm, validateProfileDocument } from "./profile-document";

/** What a read gave, held until Continue saves it or the person leaves: the CV part (to merge into the save) and the contact. */
export interface CvFill {
  part: Profile;
  contact: Contact;
}

export interface OnboardingCv {
  step: CvStep;
  /** Why the card is `failed`, and whether "Try again" is offered. */
  failure: Extract<CvOutcome, { step: "failed" }> | undefined;
  /** The file the person chose (kept through reading, a failure and a retry). */
  file: File | undefined;
  /** The name of the file the browser or the server refused. */
  badName: string | undefined;
  processor: AIRunState["processor"] | undefined;
  agreed: boolean;
  setAgreed: (agreed: boolean) => void;
  consentFailed: boolean;
  consentPending: boolean;
  /** Records the consent (the box is ticked) and goes on to the file. */
  grantConsent: () => void;
  pick: (file: File | undefined) => void;
  reject: (file: File, problem: FileProblem) => void;
  /** Reads the chosen file ("Read my CV", and "Try again" with the same file). */
  read: () => void;
  cancel: () => void;
  /** "Use a different CV": drops what the read gave and asks for another file. */
  different: () => void;
  /** Declining, "Use another way" and "Fill the form instead": back to the short form, with nothing kept. */
  leave: () => void;
}

interface Args {
  setValues: Dispatch<SetStateAction<ProfileFormValues>>;
  setFill: (fill: CvFill | undefined) => void;
  leave: () => void;
}

interface Pieces {
  setStep: (step: CvStep) => void;
  show: (outcome: CvOutcome) => void;
  setBadName: (name: string) => void;
}

/**
 * The read itself: one request, stopped by `cancel`, by leaving the method or the page. Its answer fills the form and
 * waits in `setFill`; it is never kept in the mutation's own state (reset in `finally`) or anywhere else.
 */
function useCvRead({ setValues, setFill }: Args, { setStep, show, setBadName }: Pieces) {
  const readDraft = useReadCvDraft();
  const request = useRef<AbortController | undefined>(undefined);

  useEffect(() => () => request.current?.abort(), []);

  async function run(file: File): Promise<void> {
    const controller = new AbortController();
    request.current?.abort();
    request.current = controller;
    setStep("reading");
    try {
      const answer = await readDraft.mutateAsync({ file, signal: controller.signal });
      if (controller.signal.aborted) return;
      const parsed = validateProfileDocument({ schema: "profile.v1", ...answer.cvPart });
      if (!parsed.ok) {
        show({ step: "failed", retry: true, why: "other" });
        return;
      }
      setValues((current) => mergeCvIntoForm(current, profileToForm(parsed.profile)));
      setFill({ part: parsed.profile, contact: answer.contact });
      setStep("done");
    } catch (error) {
      if (controller.signal.aborted) return;
      const outcome = outcomeOf(error);
      if (outcome.step === "badfile") setBadName(file.name);
      show(outcome);
    } finally {
      readDraft.reset();
    }
  }

  return { run, abort: () => request.current?.abort() };
}

/** The consent: ticked in the card, recorded by Continue (one consent per purpose, never pre-ticked). */
function useConsent(setStep: (step: CvStep) => void) {
  const grant = useGrantConsent();
  const [agreed, setAgreed] = useState(false);
  const [failed, setFailed] = useState(false);
  return {
    agreed,
    setAgreed,
    failed,
    pending: grant.isPending,
    grant: () => {
      setFailed(false);
      grant.mutate(undefined, {
        onSuccess: () => {
          setStep("choose");
        },
        onError: () => {
          setFailed(true);
        },
      });
    },
  };
}

/** The file the person chose, and the name of one that was refused. Files stay in memory; nothing here is stored. */
function useChosenFile(setStep: (step: CvStep) => void) {
  const [file, setFile] = useState<File | undefined>();
  const [badName, setBadName] = useState<string | undefined>();
  return {
    file,
    badName,
    setBadName,
    clear: () => {
      setFile(undefined);
    },
    pick: (next: File | undefined) => {
      setFile(next);
      if (next) setStep("choose");
    },
    reject: (rejected: File) => {
      setBadName(rejected.name);
      setStep("badfile");
    },
  };
}

export function useOnboardingCv(args: Args): OnboardingCv {
  const state = useAIRunState();
  const [step, setStep] = useState<CvStep | undefined>();
  const [failure, setFailure] = useState<OnboardingCv["failure"]>();
  const chosen = useChosenFile(setStep);
  const { file, badName, setBadName } = chosen;
  const consent = useConsent(setStep);
  const { setAgreed } = consent;
  const read = useCvRead(args, {
    setStep,
    setBadName,
    show: (outcome) => {
      setFailure(outcome.step === "failed" ? outcome : undefined);
      setStep(outcome.step);
      if (outcome.step === "consent") setAgreed(false);
    },
  });

  return {
    step: step ?? initialStep(state),
    failure,
    file,
    badName,
    processor: state.data?.processor,
    agreed: consent.agreed,
    setAgreed,
    consentFailed: consent.failed,
    consentPending: consent.pending,
    grantConsent: consent.grant,
    pick: chosen.pick,
    reject: chosen.reject,
    read: () => {
      if (file) void read.run(file);
    },
    cancel: () => {
      read.abort();
      setStep("choose");
    },
    different: () => {
      args.setFill(undefined);
      chosen.clear();
      setStep("choose");
    },
    leave: () => {
      read.abort();
      args.setFill(undefined);
      args.leave();
    },
  };
}
