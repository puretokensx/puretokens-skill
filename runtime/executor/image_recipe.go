package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var recipeKey = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,64}$`)
var invalidRecipe = errors.New("Invalid image recipe. Use named parts, explicit local attachments and a complete model request.")

func strictLocal(data []byte, v any) error {
	if !utf8.Valid(data) || !json.Valid(data) || len(data) > maxResponseBytes {
		return invalidRecipe
	}
	raw, err := decodeUniqueConfigValue(json.NewDecoder(bytes.NewReader(data)), 0)
	object, ok := raw.(map[string]any)
	if err != nil || !ok {
		return invalidRecipe
	}
	if list, ok := object["items"].([]any); ok {
		for _, entry := range list {
			if _, ok := entry.(map[string]any); !ok {
				return invalidRecipe
			}
		}
	}

	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return invalidRecipe
	}
	return nil
}
func readLocal(input io.Reader, v any) error {
	if input == nil {
		return invalidRecipe
	}
	data, err := io.ReadAll(io.LimitReader(input, maxResponseBytes+1))
	if err != nil {
		return invalidRecipe
	}
	return strictLocal(data, v)
}

// No recursive prompt history. Each slot has one current value. Empty slices
// explicitly clear inherited attachments; null removes a parameter or slot.
func inheritImage(base *imageBatchItemRequest, item imageBatchItemRequest) (imageBatchItemRequest, error) {
	if base == nil {
		return item, nil
	}
	if base.RecordPath != "" || base.Label != "" || len(base.DependsOn) > 0 || base.Kind != "" && base.Kind != "image" {
		return item, invalidRecipe
	}
	if item.Model == "" {
		item.Model = base.Model
	}
	if item.Prompt == "" {
		item.Prompt = base.Prompt
	}
	if item.Operation == "" {
		item.Operation = base.Operation
	}
	if item.MediaOperation == "" && item.Operation == base.Operation {
		item.MediaOperation = base.MediaOperation
	}
	if item.Attachments == nil {
		item.Attachments = base.Attachments
	}
	if item.Poll == nil {
		item.Poll = base.Poll
	}
	params := map[string]any{}
	maps.Copy(params, base.Parameters)
	for k, v := range item.Parameters {
		if v == nil {
			delete(params, k)
		} else {
			params[k] = v
		}
	}
	item.Parameters = params
	parts := map[string]*string{}
	maps.Copy(parts, base.Parts)
	for k, v := range item.Parts {
		if v == nil {
			delete(parts, k)
		} else {
			parts[k] = v
		}
	}
	item.Parts = parts
	return item, nil
}
func expandImage(base *imageBatchItemRequest, item imageBatchItemRequest) (imageBatchItemRequest, error) {
	item, err := inheritImage(base, item)
	if err != nil {
		return item, err
	}
	if len(item.Parts) > 32 {
		return item, invalidRecipe
	}
	keys := make([]string, 0, len(item.Parts))
	for k, v := range item.Parts {
		if !recipeKey.MatchString(k) || v == nil || strings.TrimSpace(*v) == "" {
			return item, invalidRecipe
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(item.Prompt)
	for _, k := range keys {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(*item.Parts[k])
	}
	if b.Len() > maxResponseBytes {
		return item, invalidRecipe
	}
	item.Prompt = b.String()
	item.Parts = nil
	return item, nil
}
