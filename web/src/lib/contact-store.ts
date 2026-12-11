import type { components } from "@/types/api";

// Contact details from the CV (ARCHITECTURE §14.4, FR-015). They arrive once, in the response of `POST /v1/ai-run/cv`,
// and live only here: IndexedDB, encrypted with AES-GCM under a NON-EXTRACTABLE Web Crypto key that is itself kept in
// IndexedDB (a non-extractable key can be stored but its bytes can never be read back, so a script that reaches the
// database still cannot take the key). Nothing in this module talks to the API, and nothing may send a contact back.

export type Contact = components["schemas"]["Contact"];

/** The one thing the store needs from a database: a keyed bag. IndexedDB backs it in the browser; tests pass a Map. */
export interface KeyValueStore {
  get(key: string): Promise<unknown>;
  put(key: string, value: unknown): Promise<void>;
  clear(): Promise<void>;
}

interface Deps {
  kv: KeyValueStore;
  subtle: SubtleCrypto;
  random: (length: number) => Uint8Array<ArrayBuffer>;
  session: Pick<Storage, "getItem" | "setItem" | "removeItem">;
  local: Pick<Storage, "getItem" | "setItem" | "removeItem">;
}

interface Sealed {
  iv: Uint8Array<ArrayBuffer>;
  data: ArrayBuffer;
  /** Set in "this session only" mode: the record is readable only while this tab's sessionStorage still holds it. */
  sessionId?: string;
}

const KEY_RECORD = "key";
const CONTACT_RECORD = "contact";
const SESSION_ID = "tl.contactSession";
const SESSION_ONLY = "tl.contactSessionOnly";
const IV_BYTES = 12;

export interface ContactStore {
  save(contact: Contact): Promise<void>;
  load(): Promise<Contact | undefined>;
  forget(): Promise<void>;
  getSessionOnly(): boolean;
  setSessionOnly(on: boolean): void;
}

async function aesKey(deps: Deps): Promise<CryptoKey> {
  const stored = await deps.kv.get(KEY_RECORD);
  if (stored instanceof CryptoKey) return stored;
  const key = await deps.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
  await deps.kv.put(KEY_RECORD, key);
  return key;
}

/** This tab's session id, made on first use; sessionStorage is gone when the tab closes, and with it the id. */
function sessionId(deps: Deps): string {
  const existing = deps.session.getItem(SESSION_ID);
  if (existing) return existing;
  const id = Array.from(deps.random(16), (byte) => byte.toString(16).padStart(2, "0")).join("");
  deps.session.setItem(SESSION_ID, id);
  return id;
}

async function save(deps: Deps, contact: Contact): Promise<void> {
  const key = await aesKey(deps);
  const iv = deps.random(IV_BYTES);
  const plain = new TextEncoder().encode(JSON.stringify(contact));
  const data = await deps.subtle.encrypt({ name: "AES-GCM", iv }, key, plain);
  const sealed: Sealed = { iv, data };
  if (deps.local.getItem(SESSION_ONLY) === "1") sealed.sessionId = sessionId(deps);
  await deps.kv.put(CONTACT_RECORD, sealed);
}

async function forget(deps: Deps): Promise<void> {
  await deps.kv.clear();
  deps.session.removeItem(SESSION_ID);
}

async function load(deps: Deps): Promise<Contact | undefined> {
  const sealed = (await deps.kv.get(CONTACT_RECORD)) as Sealed | undefined;
  if (!sealed) return undefined;
  // A session-only record from a closed tab: unreadable now, and removed.
  if (sealed.sessionId !== undefined && sealed.sessionId !== deps.session.getItem(SESSION_ID)) {
    await forget(deps);
    return undefined;
  }
  const key = await aesKey(deps);
  try {
    const plain = await deps.subtle.decrypt({ name: "AES-GCM", iv: sealed.iv }, key, sealed.data);
    return JSON.parse(new TextDecoder().decode(plain)) as Contact;
  } catch {
    // Unreadable (a key from another time, damaged data): nothing usable, so nothing kept.
    await forget(deps);
    return undefined;
  }
}

export function createContactStore(deps: Deps): ContactStore {
  return {
    save: (contact) => save(deps, contact),
    load: () => load(deps),
    forget: () => forget(deps),
    getSessionOnly: () => deps.local.getItem(SESSION_ONLY) === "1",
    setSessionOnly: (on) => {
      deps.local.setItem(SESSION_ONLY, on ? "1" : "0");
    },
  };
}

// --- The browser's IndexedDB, behind KeyValueStore -------------------------------------------------------------------

const DB_NAME = "tl-contact";
const STORE_NAME = "kv";

function settle<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => {
      resolve(request.result);
    };
    request.onerror = () => {
      reject(request.error ?? new Error("IndexedDB request failed"));
    };
  });
}

function openDatabase(): Promise<IDBDatabase> {
  const request = indexedDB.open(DB_NAME, 1);
  request.onupgradeneeded = () => {
    request.result.createObjectStore(STORE_NAME);
  };
  return settle(request);
}

async function inStore<T>(mode: IDBTransactionMode, run: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await openDatabase();
  try {
    return await settle(run(db.transaction(STORE_NAME, mode).objectStore(STORE_NAME)));
  } finally {
    db.close();
  }
}

export const indexedDbStore: KeyValueStore = {
  get: (key) => inStore("readonly", (store) => store.get(key)),
  put: async (key, value) => {
    await inStore("readwrite", (store) => store.put(value, key));
  },
  clear: async () => {
    await inStore("readwrite", (store) => store.clear());
  },
};

let browserStore: ContactStore | undefined;

/** The store for this page: built on first use, never at import, so a static export never touches `window`. */
export function contactStore(): ContactStore {
  browserStore ??= createContactStore({
    kv: indexedDbStore,
    subtle: crypto.subtle,
    random: (length) => crypto.getRandomValues(new Uint8Array(length)),
    session: sessionStorage,
    local: localStorage,
  });
  return browserStore;
}
