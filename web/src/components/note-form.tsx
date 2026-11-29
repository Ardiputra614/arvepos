"use client";

import Link from "next/link";
import { useActionState, useState } from "react";
import { saveNote } from "@/app/actions/notes";
import { Button } from "@/components/ui";

const TITLE_MAX = 120;
const BODY_MAX = 10_000;

export function NoteForm({ note }: { note?: { id: string; title: string | null; body: string; isPrivate: boolean; pinned: boolean; mine: boolean } }) {
  const [state, action, pending] = useActionState(saveNote, undefined);
  const [body, setBody] = useState(note?.body ?? "");
  return (
    <form action={action} className="space-y-4">
      {note ? <input type="hidden" name="id" value={note.id} /> : null}
      <input
        name="title"
        defaultValue={note?.title ?? ""}
        maxLength={TITLE_MAX}
        placeholder="Judul (opsional)"
        aria-label="Judul"
        autoFocus={!note}
        className="w-full border-0 border-b border-line bg-transparent px-1 py-2 text-2xl font-bold placeholder:text-muted/60 focus:border-brand focus:outline-none"
      />
      <div>
        <textarea
          name="body"
          value={body}
          onChange={(e) => setBody(e.target.value)}
          maxLength={BODY_MAX}
          rows={14}
          placeholder="Tulis catatan… mis. jadwal belanja, nomor supplier, pesan untuk shift berikutnya."
          aria-label="Isi catatan"
          className="w-full resize-y rounded-xl border border-line bg-surface p-4 text-base leading-relaxed shadow-[inset_0_1px_2px_rgba(15,27,23,0.04)] focus:border-brand focus:ring-2 focus:ring-brand/15 focus:outline-none"
        />
        <p className="mt-1 text-right text-xs text-muted">{body.length.toLocaleString("id-ID")} / {BODY_MAX.toLocaleString("id-ID")}</p>
      </div>
      <div className="flex flex-wrap gap-5 text-sm">
        <label className="flex items-center gap-2">
          <input type="checkbox" name="pinned" defaultChecked={note?.pinned} className="size-4 accent-brand" />
          📌 Sematkan di atas
        </label>
        {!note || note.mine ? (
          <label className="flex items-center gap-2">
            <input type="checkbox" name="isPrivate" defaultChecked={note?.isPrivate} className="size-4 accent-brand" />
            🔒 Pribadi (hanya saya yang bisa melihat)
          </label>
        ) : (
          <input type="hidden" name="isPrivate" value={note.isPrivate ? "on" : ""} />
        )}
      </div>
      {state?.error ? <p role="alert" className="text-sm text-danger">{state.error}</p> : null}
      <div className="flex gap-2">
        <Button type="submit" disabled={pending}>{pending ? "Menyimpan…" : "Simpan catatan"}</Button>
        <Link href="/notes" className="rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">Batal</Link>
      </div>
    </form>
  );
}
