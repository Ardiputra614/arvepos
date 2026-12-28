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
	rows, err := q.Query(`SELECT g.id, g.name, g.min_select, g.max_select, g.active, i.id, i.name, i.price, i.active
		FROM option_groups g LEFT JOIN option_items i ON i.group_id = g.id
		WHERE g.tenant_id = ? ORDER BY g.name ASC, g.id ASC, i.sort ASC, i.name ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []OptionGroup{}
	for rows.Next() {
		var g OptionGroup
		var id, name sql.NullString
		var price sql.NullInt64
		var active sql.NullBool
		if err := rows.Scan(&g.ID, &g.Name, &g.MinSelect, &g.MaxSelect, &g.Active, &id, &name, &price, &active); err != nil {
			return nil, err
		}
		if n := len(groups); n == 0 || groups[n-1].ID != g.ID {
			g.Items = []OptionItem{}
			groups = append(groups, g)
		}
		if id.Valid {
			last := &groups[len(groups)-1]
			last.Items = append(last.Items, OptionItem{ID: id.String, Name: name.String, Price: price.Int64, Active: active.Bool})
		}
	}
	return groups, rows.Err()
}

// ProductGroupIDs: productId (induk/produk biasa) → id grup pilihan, urut sesuai pengaturan produk.
func ProductGroupIDs(q querier, tenantID string, productIDs []string) (map[string][]string, error) {
	if len(productIDs) == 0 {
		return map[string][]string{}, nil
	}
	args := []any{tenantID}
	ph := make([]string, len(productIDs))
	for i, id := range productIDs {
		ph[i] = "?"
		args = append(args, id)
	}
	return productGroups(q, ` AND pog.product_id IN (`+strings.Join(ph, ",")+`)`, args...)
}

// TenantProductGroupIDs: kelompok pilihan semua produk toko sekaligus, tanpa daftar ID.
func TenantProductGroupIDs(q querier, tenantID string) (map[string][]string, error) {
	return productGroups(q, ``, tenantID)
}

func productGroups(q querier, filter string, args ...any) (map[string][]string, error) {
	out := map[string][]string{}
	rows, err := q.Query(`SELECT pog.product_id, pog.group_id FROM product_option_groups pog JOIN option_groups g ON g.id = pog.group_id
		WHERE g.tenant_id = ?`+filter+` ORDER BY pog.sort ASC`, args...)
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
