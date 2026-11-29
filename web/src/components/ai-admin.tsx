"use client";

import { useActionState, useState, useTransition } from "react";
import { saveAiSettings, testAiAction, type AiActionState } from "@/app/actions/ai";
import { Button, Field, Input } from "@/components/ui";
import type { AiSettings } from "@/lib/ai-chat";

export function AiSettingsForm({ settings }: { settings: AiSettings }) {
  const [state, action, pending] = useActionState<AiActionState | undefined, FormData>(saveAiSettings, undefined);
  return (
    <form action={action} className="space-y-3 text-sm">
      <label className="flex items-start gap-2">
        <input type="checkbox" name="enabled" defaultChecked={settings.enabled} className="mt-1" />
        <span>
          <strong>Aktifkan chat AI</strong>: asisten di aplikasi (web, HP, komputer) untuk semua paket, dan CS di halaman utama.
        </span>
      </label>
      <label className="flex items-start gap-2">
        <input type="checkbox" name="freeTopics" defaultChecked={settings.freeTopics} className="mt-1" />
        <span>
          <strong>Topik bebas</strong>: boleh menjawab pertanyaan di luar usaha (PR, coding, dll.). Bawaan mati supaya kuota model dipakai untuk usaha.
        </span>
      </label>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="Nama asisten">
          <Input name="assistantName" defaultValue={settings.assistantName} maxLength={40} />
        </Field>
        <Field label="CS halaman utama: pertanyaan/pengunjung/hari (0 = mati)">
          <Input name="dailyPublic" type="number" min={0} max={1000} defaultValue={settings.dailyPublic} />
        </Field>
        <Field label="Paket Gratis: pertanyaan/pengguna/hari">
          <Input name="dailyFree" type="number" min={0} max={10000} defaultValue={settings.dailyFree} />
        </Field>
        <Field label="Trial & berbayar: pertanyaan/pengguna/hari">
          <Input name="dailyPaid" type="number" min={0} max={10000} defaultValue={settings.dailyPaid} />
        </Field>
      </div>
      <Field label="Info tambahan untuk AI (promo, jam CS manusia, kebijakan refund, dll.)">
        <textarea name="extraInfo" defaultValue={settings.extraInfo} maxLength={4000} rows={5} className="w-full rounded-xl border border-line bg-surface px-3 py-2" placeholder="Contoh: Promo Oktober diskon 20% paket tahunan. CS manusia Senin–Sabtu 08.00–17.00 WIB." />
      </Field>
      <div className="flex items-center gap-3">
        <Button type="submit" disabled={pending}>
          {pending ? "Menyimpan…" : "Simpan"}
        </Button>
        {state?.error ? <p className="text-danger">{state.error}</p> : state?.ok ? <p className="text-brand">{state.ok}</p> : null}
      </div>
    </form>
  );
}

export function AiTestButton() {
  const [msg, setMsg] = useState<AiActionState>({});
  const [pending, start] = useTransition();
  return (
    <div className="flex flex-wrap items-center gap-3 text-sm">
      <Button type="button" variant="secondary" disabled={pending} onClick={() => start(async () => setMsg(await testAiAction()))}>
        {pending ? "Menguji…" : "Uji koneksi model"}
      </Button>
      {msg.error ? <p className="text-danger">{msg.error}</p> : msg.ok ? <p className="text-brand">{msg.ok}</p> : null}
    </div>
  );
}
