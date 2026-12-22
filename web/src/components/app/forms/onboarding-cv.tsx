"use client";

import type { Dispatch, ReactElement, SetStateAction } from "react";

import type { Locale } from "@/i18n/locales";

import { OnboardingCvCard } from "./onboarding-cv-card";
import type { ProfileFormValues } from "./profile-document";
import { type CvFill, useOnboardingCv } from "./use-onboarding-cv";

interface Props {
  locale: Locale;
  setValues: Dispatch<SetStateAction<ProfileFormValues>>;
  setFill: (fill: CvFill | undefined) => void;
  /** Declining, "Use another way" and "Fill the form instead". */
  leave: () => void;
}

/** Onboarding step 1's "Upload your CV" method: the card and its behaviour, mounted only while the method is chosen. */
export function OnboardingCv({ locale, setValues, setFill, leave }: Readonly<Props>): ReactElement {
  const cv = useOnboardingCv({ setValues, setFill, leave });
  return <OnboardingCvCard locale={locale} cv={cv} />;
}
