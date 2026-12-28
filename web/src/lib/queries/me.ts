"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { hashKey, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { emptyProfile } from "@/app/[locale]/(app)/profile/profile-form-state";
import { apiClient, ApiError } from "@/lib/api-client";
import { clear } from "@/lib/auth/session-tokens";
import { keys } from "@/lib/queries/keys";
import type { components, operations } from "@/types/api";

type Session = components["schemas"]["Session"];
type Profile = components["schemas"]["profile.v1"];
type Preferences = components["schemas"]["Preferences"];
type Tokens = operations["listMyTokens"]["responses"][200]["content"]["application/json"];
type SettingsBody = operations["patchMySettings"]["requestBody"]["content"]["application/json"];
type CreatedToken = operations["createMyToken"]["responses"][201]["content"]["application/json"];

/** The session almost every screen reads; the `staleTime` default means it is fetched once, not per screen. */
export function useSession(): UseQueryResult<Session> {
  return useQuery({
    queryKey: keys.me.session(),
    queryFn: () => apiClient.request("/v1/me", "get"),
  });
}

/**
 * The API answers `404` for a profile or preferences never saved (a new account). That is "nothing yet", not a
 * failure, so it resolves to the empty document; whether one is stored is `session.onboarding.has_profile`.
 */
async function emptyWhenNotFound<T>(request: Promise<T>, empty: () => T): Promise<T> {
  try {
    return await request;
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return empty();
    throw error;
  }
}

/** `enabled` false reads nothing: the caller only needs the profile in some states (the sign-in landing). */
export function useProfile(enabled = true): UseQueryResult<Profile> {
  return useQuery({
    enabled,
    queryKey: keys.me.profile(),
    queryFn: () => emptyWhenNotFound(apiClient.request("/v1/me/profile", "get"), emptyProfile),
  });
}

export function usePreferences(): UseQueryResult<Preferences> {
  return useQuery({
    queryKey: keys.me.preferences(),
    queryFn: () => emptyWhenNotFound(apiClient.request("/v1/me/preferences", "get"), (): Preferences => ({})),
  });
}

/** Name, created date and last use only — never the token value (data-model.md, Token creation). */
export function useTokens(): UseQueryResult<Tokens> {
  return useQuery({
    queryKey: keys.me.tokens(),
    queryFn: () => apiClient.request("/v1/me/tokens", "get"),
  });
}

/**
 * The generated `profile.v1` type turns the schema's `$defs` keyword into a required property, but it is not profile
 * data: the schema's root refuses it, so every save with it failed with 422 "/" (v0-27). Every profile PUT goes
 * through here, so this is the one place it is dropped. The cast only satisfies the generated type.
 */
function withoutDefs(profile: Profile): Profile {
  const body: Partial<Profile> = { ...profile };
  delete body.$defs;
  return body as Profile;
}

/**
 * `source` is where the document comes from: `paste` also makes the server refuse an incomplete result (422, the
 * missing pointers in `fields`); `form` is recorded as the source without that check. Left out, nothing is sent and the
 * server keeps the stored source (the Profile page's own save), so it never changes how the profile arrived.
 */
export interface UpdateProfileOptions {
  source?: "form" | "paste";
}

export function useUpdateProfile(options?: UpdateProfileOptions): UseMutationResult<Profile, Error, Profile> {
  const queryClient = useQueryClient();
  const source = options?.source;
  return useMutation({
    mutationFn: (profile: Profile) =>
      apiClient.request("/v1/me/profile", "put", {
        body: withoutDefs(profile),
        ...(source ? { params: { query: { source } } } : {}),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: keys.me.profile() });
      void queryClient.invalidateQueries({ queryKey: keys.me.session() });
    },
  });
}

export function useUpdatePreferences(): UseMutationResult<Preferences, Error, Preferences> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (preferences: Preferences) => apiClient.request("/v1/me/preferences", "put", { body: preferences }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: keys.me.preferences() });
      void queryClient.invalidateQueries({ queryKey: keys.me.session() });
    },
  });
}

export function useUpdateSettings(): UseMutationResult<Session, Error, SettingsBody> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (settings: SettingsBody) => apiClient.request("/v1/me/settings", "patch", { body: settings }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: keys.me.session() });
    },
  });
}

const CREATE_TOKEN_MUTATION_KEY = ["me", "createToken"] as const;

/**
 * Not optimistic (T030): being wrong about whether a token was created is
 * worse than a spinner. The creation response's plaintext `token` is
 * returned to the caller only — this mutation never writes it to the
 * query cache (see `me.test.tsx`'s cache-inspection assertion and
 * data-model.md, Token creation).
 *
 * It does land in the *mutation* cache's `state.data`, though — TanStack
 * stores whatever the `mutationFn` resolves with there regardless of
 * whether a `useMutation` caller reads `.data` (review cycle 1,
 * finding 3). `gcTime: 0` is not enough on its own: a mutation only
 * schedules garbage collection once its last observer unsubscribes
 * (component unmount), so a token dialog left open after success would
 * keep the plaintext token cached for as long as it's open. Both are
 * set: `gcTime: 0` for the unmount case, and an explicit removal in
 * `onSuccess` so the secret is gone immediately, not only once the
 * dialog closes. `onSuccess` runs before TanStack dispatches the
 * `"success"` action that would set `state.data` to the token (see
 * `Mutation#execute` in `@tanstack/query-core`), so the removal must
 * match on `mutationKey` alone — filtering by `status: "success"` here
 * would match nothing and silently do nothing.
 */
export function useCreateToken(): UseMutationResult<CreatedToken, Error, { name: string }> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationKey: CREATE_TOKEN_MUTATION_KEY,
    mutationFn: (input: { name: string }) => apiClient.request("/v1/me/tokens", "post", { body: input }),
    gcTime: 0,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: keys.me.tokens() });
      queryClient
        .getMutationCache()
        .findAll({ mutationKey: CREATE_TOKEN_MUTATION_KEY })
        .forEach((mutation) => {
          queryClient.getMutationCache().remove(mutation);
        });
    },
  });
}

/** Not optimistic, matching `useCreateToken`: a wrongly-removed token is worse than a spinner. */
export function useRevokeToken(): UseMutationResult<undefined, Error, string> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiClient.request("/v1/me/tokens/{id}", "delete", { params: { path: { id } } }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: keys.me.tokens() });
    },
  });
}

type AccountStatus = components["schemas"]["AccountStatus"];

/**
 * `POST /v1/me/pause` and `/v1/me/resume` (F21): the answer is the account's new status, written straight into the
 * session so the banner and the notice follow at once. Both are idempotent, so a repeat is harmless.
 */
function useAccountStatusChange(path: "/v1/me/pause" | "/v1/me/resume"): UseMutationResult<AccountStatus, Error, void> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => apiClient.request(path, "post"),
    onSuccess: ({ status }) => {
      queryClient.setQueryData<Session>(keys.me.session(), (session) => (session ? { ...session, status } : session));
      // Resuming: every page the pause refused reads again; the session itself was just set.
      if (status === "active") {
        const keep = hashKey(keys.me.session());
        void queryClient.invalidateQueries({ predicate: (query) => hashKey(query.queryKey) !== keep });
      }
    },
  });
}

export function usePauseAccount(): UseMutationResult<AccountStatus, Error, void> {
  return useAccountStatusChange("/v1/me/pause");
}

export function useResumeAccount(): UseMutationResult<AccountStatus, Error, void> {
  return useAccountStatusChange("/v1/me/resume");
}

/** Clears the entire cache and leaves a signed-out state (T030). */
export function useDeleteAccount(): UseMutationResult<undefined, Error, void> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => apiClient.request("/v1/me", "delete"),
    onSuccess: () => {
      queryClient.clear();
      // The account is gone: forget the stored refresh token too (shared by every tab since v0-29), with the hint.
      clear();
    },
  });
}
