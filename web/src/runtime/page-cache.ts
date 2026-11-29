// Short-lived, in-memory navigation cache. Never persisted across page reload/login.
export function createPageCache(now: () => number = Date.now, ttl = 15_000) {
  const entries = new Map<string, { value: unknown; expiresAt: number }>();
  return {
    get<T>(key: string): T | undefined {
      const entry = entries.get(key);
      if (!entry) return undefined;
      if (entry.expiresAt <= now()) {
        entries.delete(key);
        return undefined;
      }
      return entry.value as T;
    },
    set<T>(key: string, value: T): void {
      entries.set(key, { value, expiresAt: now() + ttl });
    },
    clear(): void {
      entries.clear();
    },
  };
}

export const pageCache = createPageCache();
