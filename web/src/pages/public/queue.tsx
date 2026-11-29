import Link from "next/link";
import { useParams } from "react-router";
import { TakeNumberPublic, TicketStatus } from "@/components/queue-public";
import { QueueTv } from "@/components/queue-tv";
import { QueueKiosk } from "@/components/queue-kiosk";
import { usePage, Loading, PageError, useTitle } from "@/runtime/page";
import { useQr } from "@/runtime/qr";

// Padanan app/antrean/[key], app/antrean/[key]/tv, app/antrean/tiket/[token], dan app/kios-antrean.
/* eslint-disable @typescript-eslint/no-explicit-any */

function useNoIndex() {
  // Halaman antrean tidak untuk mesin pencari (server juga mengirim meta robots noindex).
}

export function TakeNumberPage() {
  const { key = "" } = useParams();
  const { data, error } = usePage<{
    name: string;
    businessType: string;
    board: any;
  }>("antrean", `key=${encodeURIComponent(key)}`);
  useTitle(data ? `Antrean ${data.name}` : "Antrean");
  useNoIndex();
  if (error) return <PageError message={error} />;
  if (!data) return <Loading />;
  return (
    <TakeNumberPublic
      queueKey={key}
      initial={data.board}
      plateField={data.businessType === "BENGKEL"}
    />
  );
}

export function QueueTvPage() {
  const { key = "" } = useParams();
  useTitle("Layar antrean");
  const { data, error } = usePage<{ board: any; base: string }>(
    "antrean",
    `key=${encodeURIComponent(key)}`,
  );
  const qr = useQr(data?.board.online ? `${data.base}/antrean/${key}` : null, {
    margin: 1,
    width: 160,
  });
  if (error) return <PageError message={error} />;
  if (!data || (data.board.online && !qr)) return <Loading />;
  return <QueueTv queueKey={key} initial={data.board} qr={qr} />;
}

export function TicketPage() {
  const { token = "" } = useParams();
  useTitle("Nomor antrean");
  const { data, error } = usePage<{ ticket: any }>(
    "antrean-tiket",
    `token=${encodeURIComponent(token)}`,
  );
  if (error) return <PageError message={error} />;
  if (!data) return <Loading />;
  return <TicketStatus token={token} initial={data.ticket} />;
}

export function KioskPage() {
  useTitle("Kios ambil nomor");
  const { data, error } = usePage<{
    enabled: boolean;
    key?: string;
    board?: any;
  }>("kiosk");
  if (error) return <PageError message={error} />;
  if (!data) return <Loading />;
  if (!data.enabled)
    return (
      <main className="queue-public grid min-h-screen place-items-center p-6 text-center text-white">
        <div>
          <p className="text-2xl font-black">Antrean belum aktif</p>
          <Link
            href="/queue"
            className="mt-4 inline-flex rounded-xl bg-tag px-5 py-3 font-bold text-ink"
          >
            Kembali
          </Link>
        </div>
      </main>
    );
  return <QueueKiosk queueKey={data.key!} initial={data.board} />;
}
