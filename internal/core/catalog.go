package core

import (
	"database/sql"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Padanan lib/variants.ts (bacaan) dan lib/options.ts (daftar grup pilihan).

type VariantAttr struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

func validVariantValue(v string) bool {
	n := utf8.RuneCountInString(v)
	return n >= 1 && n <= 30 && !strings.Contains(v, "/")
}

// ParseVariantOptions: pilihan varian tersimpan (JSON). Data rusak = kosong (sama dengan versi Next.js).
func ParseVariantOptions(raw *string) []VariantAttr {
	out := []VariantAttr{}
	if raw == nil || *raw == "" {
		return out
	}
	var in []VariantAttr
	if json.Unmarshal([]byte(*raw), &in) != nil {
		return out
	}
	for _, a := range in {
		a.Name = strings.TrimSpace(a.Name)
		if n := utf8.RuneCountInString(a.Name); n < 1 || n > 30 || len(a.Values) < 1 || len(a.Values) > 30 {
			return []VariantAttr{}
		}
		vals := make([]string, 0, len(a.Values))
		for _, v := range a.Values {
			v = strings.TrimSpace(v)
			if !validVariantValue(v) {
				return []VariantAttr{}
			}
			vals = append(vals, v)
		}
		out = append(out, VariantAttr{a.Name, vals})
	}
	return out
}

// ValuesOfLabel: "M / Merah" → ["M","Merah"].
func ValuesOfLabel(label *string) []string {
	if label == nil || *label == "" {
		return []string{}
	}
	return strings.Split(*label, " / ")
}

type OptionItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Price  int64  `json:"price"`
	Active bool   `json:"active"`
}

type OptionGroup struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	MinSelect int          `json:"minSelect"`
	MaxSelect int          `json:"maxSelect"`
	Active    bool         `json:"active"`
	Items     []OptionItem `json:"items"`
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func ListOptionGroups(q querier, tenantID string) ([]OptionGroup, error) {
	rows, err := q.Query(`SELECT id, name, min_select, max_select, active FROM option_groups WHERE tenant_id = ? ORDER BY name ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	groups := []OptionGroup{}
	idx := map[string]int{}
	for rows.Next() {
		var g OptionGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.MinSelect, &g.MaxSelect, &g.Active); err != nil {
			rows.Close()
			return nil, err
		}
		g.Items = []OptionItem{}
		idx[g.ID] = len(groups)
		groups = append(groups, g)
	}
	rows.Close()
	if len(groups) == 0 {
		return groups, nil
	}
	items, err := q.Query(`SELECT i.group_id, i.id, i.name, i.price, i.active FROM option_items i JOIN option_groups g ON g.id = i.group_id
		WHERE g.tenant_id = ? ORDER BY i.sort ASC, i.name ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer items.Close()
	for items.Next() {
		var gid string
		var it OptionItem
		if err := items.Scan(&gid, &it.ID, &it.Name, &it.Price, &it.Active); err != nil {
			return nil, err
		}
		if i, ok := idx[gid]; ok {
			groups[i].Items = append(groups[i].Items, it)
		}
	}
	return groups, items.Err()
}

// ProductGroupIDs: productId (induk/produk biasa) → id grup pilihan, urut sesuai pengaturan produk.
func ProductGroupIDs(q querier, tenantID string, productIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(productIDs) == 0 {
		return out, nil
	}
	args := []any{tenantID}
	ph := make([]string, len(productIDs))
	for i, id := range productIDs {
		ph[i] = "?"
		args = append(args, id)
	}
	rows, err := q.Query(`SELECT pog.product_id, pog.group_id FROM product_option_groups pog JOIN option_groups g ON g.id = pog.group_id
		WHERE g.tenant_id = ? AND pog.product_id IN (`+strings.Join(ph, ",")+`) ORDER BY pog.sort ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p, g string
		if rows.Scan(&p, &g) == nil {
			out[p] = append(out[p], g)
		}
	}
	return out, rows.Err()
}

// ParseSearch: kata pencarian tanpa wildcard SQL, maks. 100 karakter.
func ParseSearch(raw string) string {
	s := strings.TrimSpace(strings.NewReplacer("%", "", "_", "").Replace(raw))
	if utf8.RuneCountInString(s) > 100 {
		s = string([]rune(s)[:100])
	}
	return s
}
