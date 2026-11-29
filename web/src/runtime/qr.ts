import { useEffect, useState } from "react";
import QRCode from "qrcode";

// QR dibuat di browser dengan pustaka yang sama dengan versi Next.js (hasil SVG sama persis).
export function useQr(text: string | null, opts: QRCode.QRCodeToStringOptions): string | null {
  const [svg, setSvg] = useState<string | null>(null);
  const key = JSON.stringify([text, opts]);
  useEffect(() => {
    let live = true;
    if (!text) {
      setSvg(null);
      return;
    }
    void QRCode.toString(text, { ...opts, type: "svg" }).then((s) => live && setSvg(s));
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return svg;
}
