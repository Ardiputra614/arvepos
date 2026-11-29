"use client";

import { Button } from "@/components/ui";

export function PosterPrint() {
  return (
    <div className="print:hidden">
      <Button onClick={() => window.print()}>Cetak poster</Button>
    </div>
  );
}
