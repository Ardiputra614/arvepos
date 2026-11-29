// Daftar kontak platform (dipakai halaman /kontak). Hanya kontak yang diisi Super Admin yang tampil.

export type Contact = Partial<Record<"whatsapp" | "phone" | "email" | "address" | "mapsUrl" | "hours" | "instagram" | "facebook" | "tiktok" | "youtube", string>>;

export function contactRows(k: Contact) {
  const rows: { key: string; label: string; value: string; href?: string; external?: boolean }[] = [];
  if (k.whatsapp) rows.push({ key: "wa", label: "WhatsApp", value: `+${k.whatsapp}`, href: `https://wa.me/${k.whatsapp}`, external: true });
  if (k.phone) rows.push({ key: "phone", label: "Telepon", value: k.phone, href: `tel:${k.phone.replace(/[^\d+]/g, "")}` });
  if (k.email) rows.push({ key: "email", label: "Email", value: k.email, href: `mailto:${k.email}` });
  if (k.address) rows.push({ key: "address", label: "Alamat", value: k.address, href: k.mapsUrl || undefined, external: true });
  if (k.hours) rows.push({ key: "hours", label: "Jam layanan", value: k.hours });
  return rows;
}

export function contactSocials(k: Contact) {
  return [
    { key: "instagram", label: "Instagram", href: k.instagram },
    { key: "tiktok", label: "TikTok", href: k.tiktok },
    { key: "youtube", label: "YouTube", href: k.youtube },
    { key: "facebook", label: "Facebook", href: k.facebook },
  ].filter((s): s is { key: string; label: string; href: string } => Boolean(s.href));
}

export function ContactList({ contact }: { contact: Contact }) {
  const rows = contactRows(contact);
  const socials = contactSocials(contact);
  if (!rows.length && !socials.length) return <p className="text-[var(--lp-muted,#6b7280)]">Kontak belum diisi.</p>;
  return (
    <div className="space-y-6">
      {contact.whatsapp ? (
        <a href={`https://wa.me/${contact.whatsapp}`} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-2 rounded-full bg-[var(--lp-accent,#0066ff)] px-6 py-3 font-bold text-[var(--lp-accent-ink,#fff)]">
          <svg viewBox="0 0 24 24" aria-hidden className="size-5" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
            <path d="M4 20l1.3-3.9A8 8 0 1 1 8 19z" />
          </svg>
          Chat lewat WhatsApp
        </a>
      ) : null}
      <dl className="divide-y divide-[var(--lp-line,#e5e7eb)] border-y border-[var(--lp-line,#e5e7eb)]">
        {rows.map((r) => (
          <div key={r.key} className="grid gap-1 py-4 sm:grid-cols-[9rem_1fr]">
            <dt className="text-sm text-[var(--lp-muted,#6b7280)]">{r.label}</dt>
            <dd className="whitespace-pre-line font-medium">
              {r.href ? (
                <a href={r.href} className="underline underline-offset-4" {...(r.external ? { target: "_blank", rel: "noopener noreferrer" } : {})}>
                  {r.value}
                </a>
              ) : (
                r.value
              )}
            </dd>
          </div>
        ))}
      </dl>
      {socials.length ? (
        <ul className="flex flex-wrap gap-2" aria-label="Media sosial">
          {socials.map((s) => (
            <li key={s.key}>
              <a href={s.href} target="_blank" rel="noopener noreferrer" className="inline-block rounded-full border border-[var(--lp-line,#e5e7eb)] px-4 py-2 text-sm font-semibold hover:border-[var(--lp-accent,#0066ff)]">
                {s.label}
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
