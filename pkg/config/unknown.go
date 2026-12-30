package config

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/VallabhPatil3078/orbit/internal/suggest"
	"go.yaml.in/yaml/v3"
)

// UnknownKey is a key that this version of Orbit does not recognise.
type UnknownKey struct {
	Key        string
	Task       string // empty for a top-level key
	Line       int
	Suggestion string // the key probably meant, if any
}

func (u UnknownKey) String() string {
	s := fmt.Sprintf("line %d: ", u.Line)
	if u.Task != "" {
		s += fmt.Sprintf("task %q: ", u.Task)
	}
	s += fmt.Sprintf("unknown key %q", u.Key)
	if u.Suggestion != "" {
		s += fmt.Sprintf(" (did you mean %q?)", u.Suggestion)
	}
	return s
}

// findUnknownKeys inspects a parsed document. Top-level keys starting with
// "x-" are left for users, typically to hold YAML anchors.
func findUnknownKeys(doc *yaml.Node) []UnknownKey {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil
	}
	var found []UnknownKey
	topLevel := yamlKeys(OrbitConfig{})
	taskLevel := yamlKeys(TaskConfig{})

	check := func(task string, known []string) func(key, value *yaml.Node) {
		return func(key, _ *yaml.Node) {
			for _, k := range known {
				if k == key.Value {
					return
				}
			}
			if task == "" && strings.HasPrefix(key.Value, "x-") {
				return
			}
			found = append(found, UnknownKey{key.Value, task, key.Line, suggest.Closest(key.Value, known)})
		}
	}

	top := check("", topLevel)
	eachEntry(doc.Content[0], 0, func(key, value *yaml.Node) {
		top(key, value)
		if key.Value == "tasks" {
			eachEntry(value, 0, func(name, task *yaml.Node) {
				eachEntry(task, 0, check(name.Value, taskLevel))
			})
		}
	})
	return found
}

// eachEntry visits a mapping's entries, following aliases and "<<" merges.
func eachEntry(n *yaml.Node, depth int, visit func(key, value *yaml.Node)) {
	if depth > 20 { // merges can only nest this deeply by mistake
		return
	}
	switch n.Kind {
	case yaml.AliasNode:
		eachEntry(n.Alias, depth+1, visit)
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, value := n.Content[i], n.Content[i+1]
			if key.Value != "<<" {
				visit(key, value)
				continue
			}
			if value.Kind == yaml.SequenceNode {
				for _, item := range value.Content {
					eachEntry(item, depth+1, visit)
				}
			} else {
				eachEntry(value, depth+1, visit)
			}
		}
	}
}

func yamlKeys(v any) []string {
	var keys []string
	t := reflect.TypeOf(v)
	for i := range t.NumField() {
		if tag := t.Field(i).Tag.Get("yaml"); tag != "" && tag != "-" {
			keys = append(keys, tag)
		}
	}
	return keys
}
