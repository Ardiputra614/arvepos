// Error yang pesannya aman ditampilkan ke pengguna (aturan bisnis).
// Error lain (database, bug) hanya dicatat di server dan pengguna
// melihat pesan umum, supaya detail internal tidak bocor.
export class BusinessError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "BusinessError";
  }
}

export function isUniqueViolation(e: unknown): boolean {
  return (
    typeof e === "object" &&
    e !== null &&
    "code" in e &&
    typeof (e as { code: unknown }).code === "string" &&
    (e as { code: string }).code.startsWith("SQLITE_CONSTRAINT")
  );
}
