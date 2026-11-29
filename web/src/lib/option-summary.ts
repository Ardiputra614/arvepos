// Padanan ruleText dan optionGroupSummaries (lib/options.ts) untuk browser.
export type OptionGroupData = { id: string; name: string; minSelect: number; maxSelect: number; active: boolean; items: { id: string; name: string; price: number; active: boolean }[] };

export function ruleText(g: Pick<OptionGroupData, "minSelect" | "maxSelect">): string {
  const req = g.minSelect > 0 ? "wajib" : "opsional";
  return g.maxSelect > 1 ? `${req}, maks. ${g.maxSelect}` : `${req}, pilih 1`;
}

export function optionGroupSummaries(groups: OptionGroupData[]) {
  return groups.map((g) => ({
    id: g.id,
    name: g.name,
    rule: ruleText(g),
    active: g.active,
    items: g.items.filter((i) => i.active).map((i) => (i.price ? `${i.name} (${i.price > 0 ? "+" : ""}${i.price.toLocaleString("id-ID")})` : i.name)).join(", "),
  }));
}
