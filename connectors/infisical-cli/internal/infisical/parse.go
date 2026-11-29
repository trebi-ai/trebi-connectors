package infisical

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
)

// first gives the first string value of the keys that the object has.
func first(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			return s
		}
	}
	return ""
}

// parseSecrets reads the JSON of export and of secrets. Both give a list of
// objects with a key and a value. The names of the keys differ between the
// commands, so this reads each known name. An object with name:value pairs
// is also valid. A secret with no path gets defPath.
func parseSecrets(b []byte, defPath string) ([]Secret, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil, nil
	}
	var list []map[string]any
	if err := json.Unmarshal(b, &list); err != nil {
		var pairs map[string]string
		if json.Unmarshal(b, &pairs) != nil {
			return nil, errors.New("infisical gave secrets that this program cannot read")
		}
		for k, v := range pairs {
			list = append(list, map[string]any{"key": k, "value": v})
		}
		sort.Slice(list, func(i, j int) bool { return list[i]["key"].(string) < list[j]["key"].(string) })
	}
	secrets := make([]Secret, 0, len(list))
	for _, m := range list {
		name := first(m, "key", "secretKey", "name")
		if name == "" {
			continue
		}
		path := first(m, "secretPath", "path")
		if path == "" {
			path = defPath
		}
		secrets = append(secrets, Secret{Name: name, Value: first(m, "value", "secretValue"), Path: path})
	}
	return secrets, nil
}

// parseProjects reads the JSON of the project list, or of one project.
func parseProjects(b []byte) ([]Project, error) {
	var raw []map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		var one map[string]any
		if json.Unmarshal(b, &one) != nil {
			return nil, errors.New("infisical gave projects that this program cannot read")
		}
		if inner, ok := one["project"].(map[string]any); ok {
			one = inner
		}
		raw = []map[string]any{one}
	}
	var ps []Project
	for _, m := range raw {
		p := Project{ID: first(m, "id", "_id", "projectId"), Name: first(m, "name", "projectName"), Slug: first(m, "slug", "projectSlug")}
		if p.ID == "" {
			continue
		}
		envs, _ := m["environments"].([]any)
		for _, e := range envs {
			switch v := e.(type) {
			case map[string]any:
				if s := first(v, "slug", "name"); s != "" {
					p.Envs = append(p.Envs, s)
				}
			case string:
				p.Envs = append(p.Envs, v)
			}
		}
		ps = append(ps, p)
	}
	return ps, nil
}
