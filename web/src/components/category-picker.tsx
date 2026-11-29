"use client";

import { useState } from "react";
import { Input } from "@/components/ui";
import { SearchSelect } from "@/components/search-select";

const NEW = "__baru__";

// Pilih kategori dari daftar kategori toko. "+ Kategori baru…" memunculkan isian untuk membuat
// kategori baru saat produk disimpan. Nilai yang dikirim tetap bernama `category` (nama kategori),
// jadi aksi saveProduct tidak berubah.
export function CategoryPicker({ categories, initial }: { categories: string[]; initial?: string }) {
  const names = [...new Set([...categories, ...(initial ? [initial] : [])])].sort((a, b) => a.localeCompare(b, "id"));
  const [choice, setChoice] = useState(initial ?? "");
  const [custom, setCustom] = useState("");
  const value = choice === NEW ? custom.trim() : choice;

  return (
    <div className="space-y-2">
      <input type="hidden" name="category" value={value} />
      <SearchSelect
        ariaLabel="Kategori"
        value={choice}
        onChange={setChoice}
        placeholder="Tanpa kategori"
        options={[{ value: "", label: "Tanpa kategori" }, ...names.map((n) => ({ value: n, label: n })), { value: NEW, label: "+ Kategori baru…" }]}
      />
      {choice === NEW ? (
        <Input value={custom} onChange={(e) => setCustom(e.target.value)} placeholder="Nama kategori baru" maxLength={60} autoFocus required />
      ) : null}
    </div>
  );
}
