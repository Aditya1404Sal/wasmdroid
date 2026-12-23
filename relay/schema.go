// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// The tools an agent's MCP client sees (tools.json, embedded) and the check of a call's arguments against their input
// schemas. An input schema may use only the keywords schema has, so tools.json cannot ask for a check that is not made.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"unicode/utf8"
)

//go:embed tools.json
var toolsJSON []byte

// tool is one entry of tools.json; its schemas stay as written for tools/list.
type tool struct {
	Name         string          `json:"name"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
	Annotations  json.RawMessage `json:"annotations"`

	input *schema
}

// schema is an input schema. Strings may have an enum, a maxLength (in characters) and a pattern; numbers a minimum
// and a maximum; objects take no property they do not name. A default fills an argument that was left out.
type schema struct {
	Type                 string             `json:"type"`
	Title                string             `json:"title"`
	Description          string             `json:"description"`
	Properties           map[string]*schema `json:"properties"`
	Required             []string           `json:"required"`
	AdditionalProperties *bool              `json:"additionalProperties"`
	Enum                 []string           `json:"enum"`
	MaxLength            *int               `json:"maxLength"`
	Pattern              string             `json:"pattern"`
	Minimum              *float64           `json:"minimum"`
	Maximum              *float64           `json:"maximum"`
	Default              json.RawMessage    `json:"default"`

	re *regexp.Regexp
}

// toolSet is tools.json in its order, and by name.
type toolSet struct {
	list   []*tool
	byName map[string]*tool
}

var tools = mustTools(toolsJSON)

func mustTools(b []byte) *toolSet {
	ts, err := loadTools(b)
	if err != nil {
		panic("tools.json: " + err.Error())
	}
	return ts
}

// loadTools reads tools.json and refuses a schema that uses another keyword or breaks its own rules.
func loadTools(b []byte) (*toolSet, error) {
	ts := &toolSet{byName: map[string]*tool{}}
	if err := strictJSON(b, &ts.list); err != nil {
		return nil, err
	}
	for _, t := range ts.list {
		if t.Name == "" || ts.byName[t.Name] != nil {
			return nil, fmt.Errorf("a tool without a name, or twice: %q", t.Name)
		}
		ts.byName[t.Name] = t
		if err := strictJSON(t.InputSchema, &t.input); err != nil {
			return nil, fmt.Errorf("%s: %v", t.Name, err)
		}
		if t.input == nil || t.input.Type != "object" {
			return nil, fmt.Errorf("%s: the input schema is no object", t.Name)
		}
		if err := t.input.prepare(t.Name); err != nil {
			return nil, err
		}
	}
	return ts, nil
}

func strictJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("more after the JSON value")
	}
	return nil
}

// prepare compiles the patterns and checks that each keyword fits its type and each default its schema.
func (s *schema) prepare(at string) error {
	bad := func(why string) error { return fmt.Errorf("%s: %s", at, why) }
	str, num := s.Type == "string", s.Type == "integer" || s.Type == "number"
	switch {
	case s.Type != "object" && s.Type != "boolean" && !str && !num:
		return bad("type " + s.Type)
	case s.Type == "object" && (s.Properties == nil || s.AdditionalProperties == nil || *s.AdditionalProperties):
		return bad("an object names its properties and takes no others")
	case s.Type != "object" && (s.Properties != nil || s.Required != nil || s.AdditionalProperties != nil):
		return bad("properties on a " + s.Type)
	case !str && (s.Enum != nil || s.MaxLength != nil || s.Pattern != ""):
		return bad("enum, maxLength or pattern on a " + s.Type)
	case !num && (s.Minimum != nil || s.Maximum != nil):
		return bad("minimum or maximum on a " + s.Type)
	}
	if s.Pattern != "" {
		re, err := regexp.Compile(s.Pattern)
		if err != nil {
			return bad(err.Error())
		}
		s.re = re
	}
	for _, k := range s.Required {
		if s.Properties[k] == nil {
			return bad("requires " + k + ", which it does not name")
		}
	}
	for k, p := range s.Properties {
		if err := p.prepare(at + "." + k); err != nil {
			return err
		}
	}
	if s.Default != nil {
		v, err := decodeArgs(s.Default)
		if err == nil {
			err = s.check(v, at)
		}
		if err != nil {
			return bad("its default: " + err.Error())
		}
	}
	return nil
}

// checkArgs checks a call's arguments against the tool's input schema; no arguments are an empty object.
func checkArgs(name string, args json.RawMessage) error {
	t := tools.byName[name]
	if t == nil {
		return fmt.Errorf("there is no tool %q", name)
	}
	v, err := decodeArgs(args)
	if err != nil {
		return errors.New("the arguments are not JSON")
	}
	return t.input.check(v, "")
}

// argsFor checks a call's arguments and fills each one left out that has a default.
func argsFor(name string, args json.RawMessage) (map[string]json.RawMessage, error) {
	if err := checkArgs(name, args); err != nil {
		return nil, err
	}
	m := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(args)) > 0 && string(bytes.TrimSpace(args)) != "null" {
		if err := json.Unmarshal(args, &m); err != nil {
			return nil, err
		}
	}
	for k, p := range tools.byName[name].input.Properties {
		if _, ok := m[k]; !ok && p.Default != nil {
			m[k] = p.Default
		}
	}
	return m, nil
}

// decodeArgs reads one JSON value, numbers kept as written; nothing or null is an empty object.
func decodeArgs(b []byte) (any, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return map[string]any{}, nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if d.More() {
		return nil, errors.New("more after the JSON value")
	}
	return v, nil
}

func (s *schema) check(v any, at string) error {
	name := at
	if name == "" {
		name = "the arguments"
	}
	switch s.Type {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", name)
		}
		for _, k := range s.Required {
			if _, ok := m[k]; !ok {
				return fmt.Errorf("%s is required", join(at, k))
			}
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := s.Properties[k]
			if p == nil {
				return fmt.Errorf("%s is not an argument of this tool", join(at, k))
			}
			if err := p.check(m[k], join(at, k)); err != nil {
				return err
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", name)
		}
		if s.Enum != nil && !oneOf(str, s.Enum) {
			return fmt.Errorf("%s must be one of %q", name, s.Enum)
		}
		if s.MaxLength != nil && utf8.RuneCountInString(str) > *s.MaxLength {
			return fmt.Errorf("%s may have at most %d characters", name, *s.MaxLength)
		}
		if s.re != nil && !s.re.MatchString(str) {
			return fmt.Errorf("%s does not match %s", name, s.Pattern)
		}
	case "integer", "number":
		n, ok := v.(json.Number)
		f, err := n.Float64()
		if !ok || err != nil || math.IsInf(f, 0) {
			return fmt.Errorf("%s must be a number", name)
		}
		if s.Type == "integer" && f != math.Trunc(f) {
			return fmt.Errorf("%s must be a whole number", name)
		}
		if s.Minimum != nil && f < *s.Minimum {
			return fmt.Errorf("%s must be at least %v", name, *s.Minimum)
		}
		if s.Maximum != nil && f > *s.Maximum {
			return fmt.Errorf("%s must be at most %v", name, *s.Maximum)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s must be true or false", name)
		}
	}
	return nil
}

func join(at, k string) string {
	if at == "" {
		return k
	}
	return at + "." + k
}

func oneOf(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
