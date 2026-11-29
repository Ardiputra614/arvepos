import Link from "next/link";
import { useParams } from "react-router";
import { formatDateTime } from "@/lib/format";
import { deleteNote } from "@/app/actions/notes";
import { Card, PageHeader } from "@/components/ui";
import { NoteForm } from "@/components/note-form";
import { ConfirmSubmit } from "@/components/confirm-submit";
import { WithPage, useTitle, d } from "@/runtime/page";

// Padanan app/(app)/notes/[id]: /notes/new = catatan baru, /notes/<id> = lihat atau ubah.
type Note = { id: string; title: string | null; body: string; isPrivate: boolean; pinned: boolean; author: string | null; mine: boolean; canEdit: boolean; createdAt: string; updatedAt: string };

export default function NotePage() {
  useTitle("Catatan");
  const { id = "" } = useParams();
  return (
    <WithPage<{ note: Note | null; now: string }> name="note" query={`id=${encodeURIComponent(id)}`}>
      {({ note: n, now }) => {
        if (!n)
          return (
            <>
              <PageHeader title="Catatan baru" subtitle={`Tanggal dibuat: ${formatDateTime(d(now))}`} />
              <Card className="max-w-3xl p-5">
                <NoteForm />
              </Card>
            </>
          );
        const meta = (
          <>
            Dibuat {formatDateTime(d(n.createdAt))}
            {n.author ? ` oleh ${n.mine ? "saya" : n.author}` : ""}
            {d(n.updatedAt).getTime() - d(n.createdAt).getTime() > 60_000 ? ` · diubah ${formatDateTime(d(n.updatedAt))}` : ""}
            {n.isPrivate ? " · 🔒 pribadi" : " · terlihat tim"}
          </>
        );
        if (!n.canEdit)
          return (
            <>
              <PageHeader title={n.title || "Tanpa judul"}>
                <Link href="/notes" className="rounded-lg border border-line bg-surface px-4 py-2 text-sm font-semibold">Kembali</Link>
              </PageHeader>
              <Card className="max-w-3xl p-5">
                <p className="mb-4 text-sm text-muted">{meta}</p>
                <p className="whitespace-pre-line break-words leading-relaxed">{n.body}</p>
                <p className="mt-6 text-xs text-muted">Hanya penulis atau Owner/Admin yang bisa mengubah catatan ini.</p>
              </Card>
            </>
          );
        return (
          <>
            <PageHeader title="Ubah catatan">
              <form action={deleteNote}>
                <input type="hidden" name="id" value={n.id} />
                <ConfirmSubmit message="Hapus catatan ini?" className="rounded-lg px-4 py-2 text-sm font-semibold text-danger hover:bg-danger-soft">Hapus</ConfirmSubmit>
              </form>
            </PageHeader>
            <Card className="max-w-3xl p-5">
              <p className="mb-3 text-sm text-muted">{meta}</p>
              <NoteForm key={n.id} note={n} />
            </Card>
          </>
        );
      }}
    </WithPage>
  );
}
