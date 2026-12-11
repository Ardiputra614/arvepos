"use client";

import { useEffect, useState } from "react";
import { Field, Select } from "@/components/ui";

type Region = { code: string; name: string };
const cache = new Map<string, Promise<Region[]>>();

// Daftar wilayah dari server (/api/regions?parent=…), disimpan selama halaman terbuka.
function load(parent: string): Promise<Region[]> {
  let p = cache.get(parent);
  if (!p) {
    p = fetch(`/api/regions?parent=${encodeURIComponent(parent)}`)
      .then((r) => (r.ok ? r.json() : { items: [] }))
      .then((d: { items?: Region[] }) => d.items ?? [])
      .catch(() => {
        cache.delete(parent);
        return [];
      });
    cache.set(parent, p);
  }
  return p;
}

function useRegions(parent: string | null) {
  const [items, setItems] = useState<Region[]>([]);
  useEffect(() => {
    let live = true;
    if (parent === null) {
      setItems([]);
      return;
    }
    load(parent).then((x) => live && setItems(x));
    return () => {
      live = false;
    };
  }, [parent]);
  return items;
}

// Provinsi → kabupaten/kota → kecamatan. Nilai dikirim sebagai provinceCode, regencyCode, districtCode.
export function RegionPicker({ initial }: { initial?: { provinceCode?: string | null; regencyCode?: string | null; districtCode?: string | null } }) {
  const [prov, setProv] = useState(initial?.provinceCode ?? "");
  const [reg, setReg] = useState(initial?.regencyCode ?? "");
  const [dist, setDist] = useState(initial?.districtCode ?? "");
  const provinces = useRegions("");
  const regencies = useRegions(prov ? prov : null);
  const districts = useRegions(reg ? reg : null);
  return (
    <div className="grid gap-4 sm:grid-cols-3">
      <Field label="Provinsi">
        <Select name="provinceCode" required value={prov} onChange={(e) => { setProv(e.target.value); setReg(""); setDist(""); }}>
          <option value="">Pilih provinsi</option>
          {provinces.map((r) => <option key={r.code} value={r.code}>{r.name}</option>)}
        </Select>
      </Field>
      <Field label="Kabupaten/kota">
        <Select name="regencyCode" required value={reg} disabled={!prov} onChange={(e) => { setReg(e.target.value); setDist(""); }}>
          <option value="">{prov ? "Pilih kabupaten/kota" : "Pilih provinsi dulu"}</option>
          {regencies.map((r) => <option key={r.code} value={r.code}>{r.name}</option>)}
        </Select>
      </Field>
      <Field label="Kecamatan">
        <Select name="districtCode" required value={dist} disabled={!reg} onChange={(e) => setDist(e.target.value)}>
          <option value="">{reg ? "Pilih kecamatan" : "Pilih kab/kota dulu"}</option>
          {districts.map((r) => <option key={r.code} value={r.code}>{r.name}</option>)}
        </Select>
      </Field>
      <p className="text-[11px] text-muted sm:col-span-3">
        Data wilayah: <a href="https://github.com/fityannugroho/idn-area-data" target="_blank" rel="noopener noreferrer" className="underline">idn-area-data</a> (ODbL).
      </p>
    </div>
  );
}
