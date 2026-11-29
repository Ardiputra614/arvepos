import type { ReactNode } from "react";

// Menampilkan isi artikel panduan dari format teks sederhana (lihat lib/guide-content.ts).
// Tidak pernah memakai HTML mentah, jadi isi dari editor aman ditampilkan.

type Block =
  | { kind: "h"; text: string }
  | { kind: "p"; text: string }
  | { kind: "ol"; items: string[] }
  | { kind: "ul"; items: string[] }
  | { kind: "tip"; text: string };

export function parseBody(body: string): Block[] {
  const blocks: Block[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length) blocks.push({ kind: "p", text: para.join(" ") });
    para = [];
  };
  for (const raw of body.replace(/\r\n/g, "\n").split("\n")) {
    const line = raw.trim();
    const last = blocks[blocks.length - 1];
    if (!line) {
      flush();
      continue;
    }
    let m: RegExpMatchArray | null;
    if ((m = line.match(/^#{2,3}\s+(.*)$/))) {
      flush();
      blocks.push({ kind: "h", text: m[1] });
    } else if ((m = line.match(/^\d+[.)]\s+(.*)$/))) {
      flush();
      if (last?.kind === "ol") last.items.push(m[1]);
      else blocks.push({ kind: "ol", items: [m[1]] });
    } else if ((m = line.match(/^[-*•]\s+(.*)$/))) {
      flush();
      if (last?.kind === "ul") last.items.push(m[1]);
      else blocks.push({ kind: "ul", items: [m[1]] });
    } else if ((m = line.match(/^>\s?(.*)$/))) {
      flush();
      if (last?.kind === "tip") last.text += ` ${m[1]}`;
      else blocks.push({ kind: "tip", text: m[1] });
    } else {
      para.push(line);
    }
  }
  flush();
  return blocks;
}

// **tebal** di dalam kalimat.
function inline(text: string): ReactNode[] {
  return text.split(/(\*\*[^*]+\*\*)/g).map((part, i) =>
    part.startsWith("**") && part.endsWith("**") && part.length > 4 ? <strong key={i}>{part.slice(2, -2)}</strong> : part,
  );
}

export function ArticleBody({ body, fill }: { body: string; fill: (s: string) => string }) {
  const blocks = parseBody(fill(body));
  return (
    <div className="space-y-5 text-[1.0625rem] leading-relaxed">
      {blocks.map((b, i) => {
        switch (b.kind) {
          case "h":
            return (
              <h2 key={i} className="pt-4 text-xl font-bold tracking-tight">
                {inline(b.text)}
              </h2>
            );
          case "p":
            return (
              <p key={i} className="max-w-prose">
                {inline(b.text)}
              </p>
            );
          case "ol":
            return (
              <ol key={i} className="max-w-prose space-y-3">
                {b.items.map((it, j) => (
                  <li key={j} className="flex gap-3">
                    <span aria-hidden className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full bg-[var(--lp-accent)] text-xs font-bold text-[var(--lp-accent-ink)]">
                      {j + 1}
                    </span>
                    <span>{inline(it)}</span>
                  </li>
                ))}
              </ol>
            );
          case "ul":
            return (
              <ul key={i} className="max-w-prose list-disc space-y-1.5 pl-6 marker:text-[var(--lp-muted)]">
                {b.items.map((it, j) => (
                  <li key={j}>{inline(it)}</li>
                ))}
              </ul>
            );
          case "tip":
            return (
              <p key={i} className="max-w-prose rounded-lg border-l-4 border-[var(--lp-tag)] bg-[var(--lp-surface)] px-4 py-3">
                {inline(b.text)}
              </p>
            );
        }
      })}
    </div>
  );
}
