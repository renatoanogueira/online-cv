package editor

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Change is a value that differs between what is online and what is saved.
type Change struct {
	Where  string `json:"where"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// changes compares two documents field by field. Blocks are matched by id, so
// reordering shows as order, not as everything different.
func changes(before, after Document) ([]Change, error) {
	flat := func(d Document) (map[string]string, error) {
		data, err := json.Marshal(d)
		if err != nil {
			return nil, err
		}
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		m := map[string]string{}
		flatten("", v, m)
		return m, nil
	}
	a, err := flat(before)
	if err != nil {
		return nil, err
	}
	b, err := flat(after)
	if err != nil {
		return nil, err
	}
	var where []string
	for k := range a {
		if a[k] != b[k] {
			where = append(where, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok && b[k] != "" {
			where = append(where, k)
		}
	}
	slices.Sort(where)
	list := []Change{}
	for _, k := range where {
		list = append(list, Change{Where: k, Before: a[k], After: b[k]})
	}
	return list, nil
}

// flatten writes every value with its path.
func flatten(path string, v any, m map[string]string) {
	join := func(part string) string {
		return strings.TrimPrefix(path+" / "+part, " / ")
	}
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if k != "id" {
				flatten(join(k), child, m)
			}
		}
	case []any:
		var ids, texts []string
		for _, child := range x {
			if block, ok := child.(map[string]any); ok {
				if id, ok := block["id"].(string); ok {
					ids = append(ids, id)
					flatten(join(id), block, m)
					continue
				}
			}
			texts = append(texts, fmt.Sprint(child))
		}
		if len(ids) > 0 {
			m[join("order")] = strings.Join(ids, ", ")
		} else {
			m[path] = strings.Join(texts, "\n")
		}
	case nil:
	default:
		m[path] = fmt.Sprint(x)
	}
}
