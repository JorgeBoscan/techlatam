import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { indexedDbStore } from "@/lib/contact-store";

import contactSchema from "../../../../../../schemas/contact.v1.json";
import { DeviceContactCard, LIMITS, parseLinks } from "./device-contact-card";

// The store's IndexedDB is a Map here, so Save, a re-mount and Forget run the real encrypt/decrypt path.
const kv = new Map<string, unknown>();
let fetchSpy: ReturnType<typeof vi.spyOn>;

beforeEach(() => {
  kv.clear();
  vi.spyOn(indexedDbStore, "get").mockImplementation((key) => Promise.resolve(kv.get(key)));
  vi.spyOn(indexedDbStore, "put").mockImplementation((key, value) => {
    kv.set(key, value);
    return Promise.resolve();
  });
  vi.spyOn(indexedDbStore, "clear").mockImplementation(() => {
    kv.clear();
    return Promise.resolve();
  });
  fetchSpy = vi.spyOn(globalThis, "fetch");
  window.localStorage.removeItem("tl.contactSessionOnly");
});

afterEach(() => {
  vi.restoreAllMocks();
});

const field = (name: string): HTMLInputElement => screen.getByRole<HTMLInputElement>("textbox", { name });

async function fillAndSave(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  await user.type(field("Name"), "Ana Sample");
  await user.type(field("Email"), "ana@example.com");
  await user.type(field("Phone"), "+57 300 000 0000");
  await user.type(field("City"), "Bogotá");
  await user.type(field("Profile links"), "https://github.com/ana, https://example.com/in/ana");
  await user.click(screen.getByRole("button", { name: "Save on this device" }));
  await screen.findByText("Your contact details were saved on this device.");
}

describe("Contact details on this device (v1-37)", () => {
  it("saves the typed values, and a re-mount with the same store shows them again", async () => {
    const user = userEvent.setup();
    const first = render(<DeviceContactCard locale="en" />);
    await fillAndSave(user);
    first.unmount();

    render(<DeviceContactCard locale="en" />);
    await waitFor(() => {
      expect(field("Name").value).toBe("Ana Sample");
    });
    expect(field("Email").value).toBe("ana@example.com");
    expect(field("Phone").value).toBe("+57 300 000 0000");
    expect(field("City").value).toBe("Bogotá");
    expect(field("Profile links").value).toBe("https://github.com/ana https://example.com/in/ana");
  });

  it("makes no request on Save or Forget", async () => {
    const user = userEvent.setup();
    render(<DeviceContactCard locale="en" />);
    await fillAndSave(user);
    await user.click(screen.getByRole("button", { name: "Forget on this device" }));
    await screen.findByText("Your contact details were removed from this device.");
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("Forget empties the fields and the store", async () => {
    const user = userEvent.setup();
    const first = render(<DeviceContactCard locale="en" />);
    await fillAndSave(user);
    await user.click(screen.getByRole("button", { name: "Forget on this device" }));
    await screen.findByText("Your contact details were removed from this device.");
    expect(field("Name").value).toBe("");
    expect(field("Profile links").value).toBe("");
    first.unmount();

    render(<DeviceContactCard locale="en" />);
    await screen.findByRole("button", { name: "Save on this device" });
    await waitFor(() => {
      expect(kv.has("contact")).toBe(false);
    });
    expect(field("Name").value).toBe("");
  });

  it("uses the native limits and input types of the contact.v1 schema", () => {
    render(<DeviceContactCard locale="en" />);
    expect(field("Name").maxLength).toBe(200);
    expect(field("Email").type).toBe("email");
    expect(field("Email").maxLength).toBe(320);
    expect(field("Phone").type).toBe("tel");
    expect(field("Phone").maxLength).toBe(40);
    expect(field("City").maxLength).toBe(100);
  });

  it("keeps its limits equal to schemas/contact.v1.json", () => {
    const { name, email, phone, city, links } = contactSchema.properties;
    expect(LIMITS).toEqual({
      name: name.maxLength,
      email: email.maxLength,
      phone: phone.maxLength,
      city: city.maxLength,
      links: links.maxItems,
      link: links.items.maxLength,
    });
  });

  it("without IndexedDB the fields start empty and Save shows the error", async () => {
    const user = userEvent.setup();
    vi.spyOn(indexedDbStore, "get").mockRejectedValue(new Error("IndexedDB is not available"));
    vi.spyOn(indexedDbStore, "put").mockRejectedValue(new Error("IndexedDB is not available"));
    render(<DeviceContactCard locale="en" />);
    expect(field("Name").value).toBe("");
    await user.type(field("Name"), "Ana Sample");
    await user.click(screen.getByRole("button", { name: "Save on this device" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "We couldn’t update the contact details on this device. Try again.",
    );
  });

  it("refuses a profile link that is not a web address, without saving", async () => {
    const user = userEvent.setup();
    render(<DeviceContactCard locale="en" />);
    await user.type(field("Profile links"), "not a link");
    await user.click(screen.getByRole("button", { name: "Save on this device" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/must be web addresses/);
    expect(kv.has("contact")).toBe(false);
  });
});

describe("parseLinks", () => {
  it("splits on whitespace and commas and drops empty entries", () => {
    expect(parseLinks(" https://a.example,, https://b.example\nhttps://c.example ")).toEqual([
      "https://a.example",
      "https://b.example",
      "https://c.example",
    ]);
    expect(parseLinks("")).toEqual([]);
  });

  it("refuses more than ten links, a link over 500 characters and a non-address", () => {
    expect(
      parseLinks(Array.from({ length: 11 }, (_, i) => `https://a.example/${String(i)}`).join(" ")),
    ).toBeUndefined();
    expect(parseLinks(`https://a.example/${"x".repeat(500)}`)).toBeUndefined();
    expect(parseLinks("nope")).toBeUndefined();
  });

  it("accepts only http and https: a javascript:, data: or mailto: link is refused", () => {
    expect(parseLinks("http://a.example https://b.example")).toHaveLength(2);
    for (const bad of ["javascript:alert(1)", "data:text/html,x", "mailto:a@b.example", "ftp://a.example"]) {
      expect(parseLinks(bad)).toBeUndefined();
      expect(parseLinks(`https://a.example ${bad}`)).toBeUndefined();
    }
  });
});
