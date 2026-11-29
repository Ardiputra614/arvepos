// Ubah byte ESC/POS struk (dari server, sama dengan yang dikirim ke printer Bluetooth) menjadi gambar hitam-putih murni
// selebar titik printer (58 mm = 384 titik, 80 mm = 576 titik). Dicetak lewat browser, gambar 1-bit ini tidak punya tepi
// abu-abu, jadi driver printer termal tidak membuat bayangan/halo di sekitar huruf seperti saat mencetak teks biasa.
// Perintah yang dikenali hanya yang dipakai BuildReceipt: ESC @, ESC a, ESC E, GS !, GS v 0, LF, GS V.

const FONT = '"Liberation Mono", "DejaVu Sans Mono", Consolas, "Courier New", monospace';
const CHAR_W = 12; // titik per huruf (font A printer termal: 12 x 24)
const LINE_H = 24;

type Seg = { text: string; bold: boolean; sw: number; sh: number };
type Op = { kind: "text"; align: number; segs: Seg[] } | { kind: "image"; align: number; w: number; h: number; bits: Uint8Array };

function parse(b: Uint8Array): Op[] {
  const ops: Op[] = [];
  let align = 0, bold = false, sw = 1, sh = 1;
  let segs: Seg[] = [];
  const push = (ch: string) => {
    const last = segs[segs.length - 1];
    if (last && last.bold === bold && last.sw === sw && last.sh === sh) last.text += ch;
    else segs.push({ text: ch, bold, sw, sh });
  };
  for (let i = 0; i < b.length; i++) {
    const c = b[i];
    if (c === 0x0a) {
      ops.push({ kind: "text", align, segs });
      segs = [];
    } else if (c === 0x1b) {
      const n = b[i + 1];
      if (n === 0x40) {
        align = 0; bold = false; sw = 1; sh = 1; i += 1;
      } else if (n === 0x61) {
        align = b[i + 2] % 3; i += 2;
      } else if (n === 0x45) {
        bold = (b[i + 2] & 1) === 1; i += 2;
      } else if (n === 0x37) {
        i += 4; // ESC 7 n1 n2 n3 (kepekatan)
      } else i += 1;
    } else if (c === 0x1d) {
      const n = b[i + 1];
      if (n === 0x21) {
        const v = b[i + 2];
        sw = (v >> 4) + 1; sh = (v & 15) + 1; i += 2;
      } else if (n === 0x76 && b[i + 2] === 0x30) {
        const xb = b[i + 4] | (b[i + 5] << 8), h = b[i + 6] | (b[i + 7] << 8);
        const len = xb * h;
        ops.push({ kind: "image", align, w: xb * 8, h, bits: b.slice(i + 8, i + 8 + len) });
        i += 7 + len;
      } else if (n === 0x56) {
        break; // potong kertas: selesai
      } else if (n === 0x28) {
        i += 3 + (b[i + 3] | (b[i + 4] << 8)); // GS ( x pL pH ...
      } else i += 1;
    } else if (c === 0x12 && b[i + 1] === 0x23) {
      i += 2; // DC2 # n
    } else if (c >= 0x20 && c <= 0x7e) push(String.fromCharCode(c));
  }
  if (segs.length) ops.push({ kind: "text", align, segs });
  return ops;
}

/** Gambar struk sebagai data URL PNG 1-bit, atau null bila browser tidak mendukung canvas. */
export function escposToImage(bytes: Uint8Array, paper: "58" | "80"): string | null {
  const width = paper === "58" ? 384 : 576;
  const ops = parse(bytes);
  const height = ops.reduce((h, o) => h + (o.kind === "image" ? o.h : LINE_H * Math.max(1, ...o.segs.map((s) => s.sh))), 0) + 8;
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, 0, width, height);
  ctx.fillStyle = "#000";
  ctx.textBaseline = "alphabetic";
  // Ukuran huruf supaya satu karakter tepat 12 titik.
  ctx.font = `100px ${FONT}`;
  const size = (100 * CHAR_W) / Math.max(1, ctx.measureText("M").width);

  let y = 0;
  for (const o of ops) {
    if (o.kind === "image") {
      const x0 = o.align === 1 ? Math.floor((width - o.w) / 2) : o.align === 2 ? width - o.w : 0;
      const xb = o.w / 8;
      for (let r = 0; r < o.h; r++)
        for (let x = 0; x < o.w; x++) if (o.bits[r * xb + (x >> 3)] & (0x80 >> (x & 7))) ctx.fillRect(x0 + x, y + r, 1, 1);
      y += o.h;
      continue;
    }
    const lh = LINE_H * Math.max(1, ...o.segs.map((s) => s.sh));
    const lineW = o.segs.reduce((w, s) => w + s.text.length * CHAR_W * s.sw, 0);
    let x = o.align === 1 ? Math.floor((width - lineW) / 2) : o.align === 2 ? width - lineW : 0;
    for (const s of o.segs) {
      ctx.save();
      ctx.translate(x, y + lh - 5 * s.sh);
      ctx.scale(s.sw, s.sh);
      ctx.font = `${s.bold ? "bold " : ""}${size}px ${FONT}`;
      // Satu per satu supaya kolom tetap lurus walau lebar huruf font cadangan sedikit berbeda.
      for (let k = 0; k < s.text.length; k++) ctx.fillText(s.text[k], k * CHAR_W, 0, CHAR_W);
      ctx.restore();
      x += s.text.length * CHAR_W * s.sw;
    }
    y += lh;
  }
  // Hitam-putih murni: tanpa titik abu-abu di tepi huruf.
  const img = ctx.getImageData(0, 0, width, height);
  const d = img.data;
  for (let i = 0; i < d.length; i += 4) {
    const v = d[i] * 0.299 + d[i + 1] * 0.587 + d[i + 2] * 0.114 < 150 ? 0 : 255;
    d[i] = d[i + 1] = d[i + 2] = v;
    d[i + 3] = 255;
  }
  ctx.putImageData(img, 0, 0);
  return canvas.toDataURL("image/png");
}
