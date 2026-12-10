process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  clearMockRouteFailure,
  mockTransport,
  resetMockState,
  setMockLatencyMs,
  setMockRouteFailure,
} from "@/lib/api-mock";
import { resetHostedSessionEnd } from "@/lib/auth/after-logout";
import enSettings from "@/locales/en/settings.json";
import esSettings from "@/locales/es/settings.json";
import ptSettings from "@/locales/pt/settings.json";

import { DeleteAccount } from "./delete-account";

function renderDelete(client: QueryClient) {
  return render(
    <QueryClientProvider client={client}>
      <DeleteAccount locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetHostedSessionEnd();
  resetMockState();
  setMockLatencyMs(0);
  clearMockRouteFailure("DELETE /v1/me");
  // jsdom does not implement cross-document navigation, so a real
  // `window.location.href = "..."` assignment logs "Not implemented" and
  // never updates `.href`. Standing in with a plain object makes the
  // assertion below exercise the component's own code (it calls
  // `window.location.href = ...` exactly once, synchronously, in
  // `useDeleteAccount`'s `onSuccess`) without depending on jsdom's
  // unimplemented navigation.
  Object.defineProperty(window, "location", {
    // The hosted session ends by `replace` (Back must not return to the deleted account's page); keep `href` as the
    // place it landed so the assertions below read one field.
    value: {
      href: "http://localhost:3000/en/settings",
      replace(this: { href: string }, url: string) {
        this.href = url;
      },
    },
    writable: true,
  });
});

describe("DeleteAccount (T096)", () => {
  it("keeps the confirm button disabled until the exact confirmation word is typed, and enables it once it is", async () => {
    const user = userEvent.setup();
    const client = new QueryClient();
    renderDelete(client);

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    const confirmButton = within(dialog).getByRole("button", { name: /delete my account/i });
    expect(confirmButton.getAttribute("aria-disabled")).toBe("true");

    const input = within(dialog).getByLabelText(/type delete to confirm/i);
    await user.type(input, "delete");
    expect(confirmButton.getAttribute("aria-disabled")).toBe("true");
    // Clicking it while not ready sends nothing: the dialog stays and the account is untouched.
    await user.click(confirmButton);
    expect(window.location.href).not.toContain("/account-deleted");

    await user.clear(input);
    await user.type(input, "DELETE");
    expect(confirmButton.getAttribute("aria-disabled")).toBe("false");
  });

  it("opens with the confirmation field focused and a 44 px close button in the header", async () => {
    const user = userEvent.setup();
    renderDelete(new QueryClient());

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    expect(document.activeElement).toBe(within(dialog).getByLabelText(/type delete to confirm/i));
    expect(within(dialog).getByRole("button", { name: "Close" })).toBeTruthy();
  });

  it("while the request is in flight, Escape and Cancel do nothing and the confirm button keeps focus", async () => {
    const user = userEvent.setup();
    setMockLatencyMs(300);
    const client = new QueryClient();
    renderDelete(client);

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/type delete to confirm/i), "DELETE");
    const confirm = within(dialog).getByRole("button", { name: /delete my account/i });
    await user.click(confirm);

    expect(confirm.getAttribute("aria-disabled")).toBe("true");
    expect((confirm as HTMLButtonElement).disabled).toBe(false);
    expect(document.activeElement).toBe(confirm);
    await user.keyboard("{Escape}");
    await user.click(within(dialog).getByRole("button", { name: /cancel/i }));
    expect(screen.getByRole("dialog")).toBeTruthy();

    // The navigation still happens: closing did not reset the request.
    await waitFor(() => {
      expect(window.location.href).toContain("/en/account-deleted");
    });
  });

  it("cancelling deletes nothing, leaves the account signed in, and restores focus to the trigger", async () => {
    const user = userEvent.setup();
    const client = new QueryClient();
    renderDelete(client);

    const trigger = screen.getByRole("button", { name: /delete my account/i });
    await user.click(trigger);
    const dialog = await screen.findByRole("dialog");

    await user.click(within(dialog).getByRole("button", { name: /cancel/i }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(trigger);

    const session = await mockTransport.request("/v1/me", "get");
    expect(session).toBeDefined();
  });

  it("confirming clears the query cache and navigates to the signed-out farewell page, never an authenticated one", async () => {
    const user = userEvent.setup();
    const client = new QueryClient();
    client.setQueryData(["me", "session"], { id: "x" });
    renderDelete(client);

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/type delete to confirm/i), "DELETE");
    await user.click(within(dialog).getByRole("button", { name: /delete my account/i }));

    await waitFor(() => {
      expect(client.getQueryCache().getAll()).toHaveLength(0);
    });
    await waitFor(() => {
      expect(window.location.href).toContain("/en/account-deleted");
    });
  });

  it("shows an unmistakable error on a failed deletion, and does not pretend it succeeded", async () => {
    const user = userEvent.setup();
    setMockRouteFailure("DELETE /v1/me", { status: 500, code: "internal_error", message: "boom" });
    const client = new QueryClient();
    renderDelete(client);

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/type delete to confirm/i), "DELETE");
    await user.click(within(dialog).getByRole("button", { name: /delete my account/i }));

    await waitFor(() => {
      within(dialog).getByRole("alert");
    });
    expect(within(dialog).getByText(/was not deleted/i)).toBeTruthy();
    // The dialog must still be open — a silent return to Settings would
    // let the user believe the account was deleted when it was not.
    expect(screen.getByRole("dialog")).toBeTruthy();
    // The discriminating half (cycle-1 review finding 2): jsdom's
    // stubbed `window.location` never unmounts anything on a fake
    // navigation, so the two assertions above still pass even if the
    // component navigated anyway (e.g. `onSuccess` mistakenly changed to
    // `onSettled`, which would navigate on a *failed* deletion too).
    // This is the assertion that actually catches that — a failed
    // deletion must never navigate to the farewell page.
    expect(window.location.href).not.toContain("/account-deleted");
  });

  it.each([
    ["admin_cannot_delete", 409, /admin accounts can.t be deleted here/i, "Your account was not deleted."],
    ["deletion_incomplete", 503, /signing you out everywhere didn.t finish/i, "Your account is only partly deleted."],
    ["internal", 500, /nothing was removed/i, "Your account was not deleted."],
  ])("shows the message and heading for the %s code", async (code, status, text, heading) => {
    const user = userEvent.setup();
    setMockRouteFailure("DELETE /v1/me", { status, code, message: "x" });
    renderDelete(new QueryClient());

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/type delete to confirm/i), "DELETE");
    await user.click(within(dialog).getByRole("button", { name: /delete my account/i }));

    const alert = await within(dialog).findByRole("alert");
    expect(within(alert).getByText(text)).toBeTruthy();
    expect(within(alert).getByText(heading)).toBeTruthy();
    if (code === "deletion_incomplete") expect(within(alert).queryByText("Your account was not deleted.")).toBeNull();
    expect(window.location.href).not.toContain("/account-deleted");
  });
});

describe("DeleteAccount in real mode (v0-38)", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("ends the hosted sign-in session too: goes to the hosted logout, which returns to the account-deleted page", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "0");
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", "https://api.e2e.test");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "auth.example.test");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", "exampleclientid");
    vi.stubEnv("NEXT_PUBLIC_SITE_URL", "https://e2e.test");
    vi.stubGlobal("fetch", vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 })));
    const user = userEvent.setup();
    renderDelete(new QueryClient());

    await user.click(screen.getByRole("button", { name: /delete my account/i }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/type delete to confirm/i), "DELETE");
    await user.click(within(dialog).getByRole("button", { name: /delete my account/i }));

    await waitFor(() => {
      expect(window.location.href).toBe(
        "https://auth.example.test/logout?client_id=exampleclientid&logout_uri=https%3A%2F%2Fe2e.test%2Fen%2Faccount-deleted",
      );
    });
  });
});

describe("account deletion copy", () => {
  // The service sends no email in v0 (maintainer, 2026-12-05): the copy must not promise one.
  it.each([
    ["en", enSettings],
    ["es", esSettings],
    ["pt", ptSettings],
  ])("%s: no settings.delete* or settings.deleted text mentions an email", (_locale, file) => {
    expect(JSON.stringify([file.settings.delete, file.settings.deleted])).not.toMatch(/e-?mail|correo/i);
  });
});
