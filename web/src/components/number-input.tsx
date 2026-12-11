import { useEffect, useState, type InputHTMLAttributes } from "react";
import { INPUT_BASE } from "@/components/ui";

// Kolom angka yang ramah diketik: boleh dihapus kosong lalu diisi ulang tanpa berubah sendiri.
// Angka hanya dijepit ke min/max (atau diganti fallback saat kosong) waktu keluar kolom.
type Props = Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "onChange" | "type" | "min" | "max"> & {
  value: number | null | undefined;
  onValueChange: (n: number) => void;
  min?: number;
  max?: number;
  fallback?: number;
  allowDecimal?: boolean;
  ui?: boolean;
};

export function NumberInput({ value, onValueChange, min, max, fallback = 0, allowDecimal = false, ui = false, className, onBlur, ...rest }: Props) {
  const [text, setText] = useState(value == null ? "" : String(value));

  // Ikuti perubahan dari luar (misalnya setelah simpan), tetapi jangan menimpa teks yang sedang diketik.
  useEffect(() => {
    const parsed = text.trim() === "" ? NaN : Number(text);
    if (value == null) {
      if (text !== "") setText("");
    } else if (parsed !== value) {
      setText(String(value));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value]);

  const clamp = (n: number) => {
    let v = n;
    if (min != null) v = Math.max(min, v);
    if (max != null) v = Math.min(max, v);
    return v;
  };

  return (
    <input
      {...rest}
      type="text"
      inputMode={allowDecimal ? "decimal" : "numeric"}
      autoComplete="off"
      value={text}
      onChange={(e) => {
        const raw = allowDecimal ? e.target.value.replace(/[^\d.,]/g, "").replace(",", ".") : e.target.value.replace(/\D/g, "");
        setText(raw);
        const n = Number(raw);
        if (raw.trim() !== "" && Number.isFinite(n)) onValueChange(n);
      }}
      onBlur={(e) => {
        const n = text.trim() === "" || !Number.isFinite(Number(text)) ? fallback : clamp(Number(text));
        setText(String(n));
        onValueChange(n);
        onBlur?.(e);
      }}
      className={ui ? `${INPUT_BASE} ${className ?? ""}` : className}
    />
  );
}
