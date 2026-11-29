package rbw

import "strings"

// Found is the result of a lookup.
type Found int

// The results of a lookup.
const (
	Missing Found = iota
	Unique
	Ambiguous
)

// Index finds the items that a ref names.
type Index struct {
	byRef map[string][]Entry
}

// NewIndex indexes the entries by their refs.
func NewIndex(entries []Entry) Index {
	ix := Index{byRef: make(map[string][]Entry, len(entries))}
	for _, e := range entries {
		ix.byRef[e.Ref()] = append(ix.byRef[e.Ref()], e)
	}
	return ix
}

// Lookup finds the item and the field of a ref: Folder/Item#field. With no
// field, the field is password. A name can hold #, so the whole ref also
// counts as an item name with the password field.
func (ix Index) Lookup(ref string) (Entry, string, Found) {
	type candidate struct{ key, field string }
	var cands []candidate
	if i := strings.LastIndex(ref, "#"); i >= 0 {
		field := ref[i+1:]
		if field == "" {
			field = "password"
		}
		cands = append(cands, candidate{ref[:i], field})
	}
	cands = append(cands, candidate{ref, "password"})
	for _, c := range cands {
		switch hits := ix.byRef[c.key]; len(hits) {
		case 0:
		case 1:
			return hits[0], c.field, Unique
		default:
			return hits[0], c.field, Ambiguous
		}
	}
	return Entry{}, "", Missing
}
