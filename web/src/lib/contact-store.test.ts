import { beforeEach, describe, expect, it } from "vitest";

import { type Contact, createContactStore, type KeyValueStore } from "@/lib/contact-store";

const CONTACT: Contact = {
  name: "Ana Pérez",
  email: "ana@example.test",
  phone: "+52 55 0000 0000",
  city: "Mexico City",
  links: ["https://example.test/ana"],
};

function memoryKv(): KeyValueStore & { records: Map<string, unknown> } {
  const records = new Map<string, unknown>();
  return {
    records,
    get: (key) => Promise.resolve(records.get(key)),
    put: (key, value) => {
      records.set(key, value);
      return Promise.resolve();
    },
    clear: () => {
      records.clear();
      return Promise.resolve();
    },
  };
}

function memoryStorage(): Storage {
  const map = new Map<string, string>();
  return {
    get length() {
      return map.size;
    },
    clear: () => {
      map.clear();
    },
    getItem: (key) => map.get(key) ?? null,
    key: (index) => Array.from(map.keys()).at(index) ?? null,
    removeItem: (key) => {
      map.delete(key);
    },
    setItem: (key, value) => {
      map.set(key, value);
    },
  };
}

function build(kv = memoryKv(), session = memoryStorage(), local = memoryStorage()) {
  const store = createContactStore({
    kv,
    subtle: crypto.subtle,
    random: (length) => crypto.getRandomValues(new Uint8Array(length)),
    session,
    local,
  });
  return { store, kv, session, local };
}

describe("contact store", () => {
  let ctx: ReturnType<typeof build>;
  beforeEach(() => {
    ctx = build();
  });

  it("round-trips a contact through encryption", async () => {
    await ctx.store.save(CONTACT);
    expect(await ctx.store.load()).toEqual(CONTACT);
  });

  it("keeps no plain text: the stored record holds none of the contact values", async () => {
    await ctx.store.save(CONTACT);
    const sealed = ctx.kv.records.get("contact") as { iv: Uint8Array; data: ArrayBuffer };
    const bytes = new TextDecoder("latin1").decode(sealed.data);
    for (const secret of [CONTACT.name, CONTACT.email, CONTACT.phone, CONTACT.city]) {
      expect(bytes).not.toContain(secret);
      expect(Array.from(ctx.kv.records.keys()).join(" ")).not.toContain(secret ?? "");
    }
  });

  it("uses a non-extractable key: its bytes cannot be read back", async () => {
    await ctx.store.save(CONTACT);
    const key = ctx.kv.records.get("key") as CryptoKey;
    expect(key.extractable).toBe(false);
    await expect(crypto.subtle.exportKey("raw", key)).rejects.toThrow();
  });

  it("uses a fresh nonce for every save", async () => {
    await ctx.store.save(CONTACT);
    const first = (ctx.kv.records.get("contact") as { iv: Uint8Array }).iv;
    await ctx.store.save(CONTACT);
    const second = (ctx.kv.records.get("contact") as { iv: Uint8Array }).iv;
    expect(Array.from(first)).not.toEqual(Array.from(second));
  });

  it("forget clears the contact and the key", async () => {
    await ctx.store.save(CONTACT);
    await ctx.store.forget();
    expect(ctx.kv.records.size).toBe(0);
    expect(await ctx.store.load()).toBeUndefined();
  });

  it("reads nothing when nothing was saved", async () => {
    expect(await ctx.store.load()).toBeUndefined();
  });

  it("drops a record it cannot decrypt instead of returning garbage", async () => {
    await ctx.store.save(CONTACT);
    const sealed = ctx.kv.records.get("contact") as { iv: Uint8Array; data: ArrayBuffer };
    const bytes = new Uint8Array(sealed.data);
    bytes.set([(bytes.at(0) ?? 0) ^ 0xff], 0);
    expect(await ctx.store.load()).toBeUndefined();
    expect(ctx.kv.records.size).toBe(0);
  });

  describe("this session only", () => {
    it("is off by default and remembers the choice", () => {
      expect(ctx.store.getSessionOnly()).toBe(false);
      ctx.store.setSessionOnly(true);
      expect(ctx.store.getSessionOnly()).toBe(true);
      ctx.store.setSessionOnly(false);
      expect(ctx.store.getSessionOnly()).toBe(false);
    });

    it("reads back in the same tab", async () => {
      ctx.store.setSessionOnly(true);
      await ctx.store.save(CONTACT);
      expect(await ctx.store.load()).toEqual(CONTACT);
    });

    it("is gone once the tab is closed (a new sessionStorage), and the record is removed", async () => {
      ctx.store.setSessionOnly(true);
      await ctx.store.save(CONTACT);
      const reopened = build(ctx.kv, memoryStorage(), ctx.local);
      expect(await reopened.store.load()).toBeUndefined();
      expect(ctx.kv.records.size).toBe(0);
    });

    it("a stored (not session-only) contact survives a new tab", async () => {
      await ctx.store.save(CONTACT);
      const reopened = build(ctx.kv, memoryStorage(), ctx.local);
      expect(await reopened.store.load()).toEqual(CONTACT);
    });

    it("forget also drops the tab's session id", async () => {
      ctx.store.setSessionOnly(true);
      await ctx.store.save(CONTACT);
      await ctx.store.forget();
      expect(ctx.session.getItem("tl.contactSession")).toBeNull();
    });
  });
});
