package main

import (
	"os"
	"path/filepath"
	"strings"
)

func credentialFromOctopRoot(root string, getenv func(string) string) (string, error) {
	for _, key := range []string{"OCTOP_DATABASE_URL", "OCTOP_DATABASE_DRIVER", "OCTOP_DATABASE_SQLITE_PATH", "OCTOP_DATABASE_HOST", "OCTOP_DATABASE_PORT", "OCTOP_DATABASE_NAME", "OCTOP_DATABASE_USER", "OCTOP_DATABASE_PASSWORD"} {
		if getenv(key) != "" {
			return "", clientFormatFailure()
		}
	}
	config, err := readClientJSON(filepath.Join(root, "config.json"), false)
	if err != nil && !os.IsNotExist(err) {
		return "", clientFormatFailure()
	}
	if err == nil {
		document := jsonObject(config)
		if document == nil {
			return "", clientFormatFailure()
		}
		if value, exists := document["database"]; exists {
			database := jsonObject(value)
			if database == nil {
				return "", clientFormatFailure()
			}
			for _, key := range []string{"driver", "sqlite_path", "url"} {
				if value, exists := database[key]; exists {
					text, ok := value.(string)
					if !ok || (key == "driver" && text != "sqlite") ||
						(key == "sqlite_path" && text != "octop.db") || (key == "url" && text != "") {
						return "", clientFormatFailure()
					}
				}
			}
		}
	}
	return credentialFromOctopDatabase(filepath.Join(root, "octop.db"))
}

func checkOctopDatabasePath(path string) (os.FileInfo, error) {
	if err := checkClientFile(path); err != nil {
		return nil, err
	}
	before, err := os.Lstat(path)
	if err != nil || !singleLinkFile(path, before) {
		return nil, clientFormatFailure()
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		companion := path + suffix
		info, err := os.Lstat(companion)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || !singleLinkFile(companion, info) || checkClientFile(companion) != nil {
			return nil, clientFormatFailure()
		}
	}
	return before, nil
}

func credentialFromOctopDatabase(path string) (string, error) {
	before, err := checkOctopDatabasePath(path)
	if err != nil {
		return "", clientFormatFailure()
	}
	// Read-only B-tree + committed WAL snapshot. Never creates files, runs
	// SQLite triggers/functions, or ignores committed WAL updates.
	snap, err := openSQLiteSnapshot(path)
	if err != nil {
		return "", clientFormatFailure()
	}
	defer snap.close()
	for _, table := range []string{"providers", "settings"} {
		if _, ok := snap.table(table); !ok {
			return "", clientFormatFailure()
		}
	}
	active := ""
	var settingsFormatErr bool
	if err := snap.scanTable("settings", 0, func(row map[string]sqliteValue) (bool, error) {
		key, ok := row["key"].text()
		if !ok || key != "active_model" {
			return true, nil
		}
		if row["value"].isNull() {
			return true, nil
		}
		val, ok := row["value"].blobOrTextBytes()
		if !ok || len(val) > 1024 {
			settingsFormatErr = true
			return false, nil
		}
		active = string(val)
		return true, nil
	}); err != nil || settingsFormatErr {
		return "", clientFormatFailure()
	}
	selectedName, model, hasSelection := strings.Cut(active, "/")
	if active != "" && (!hasSelection || selectedName == "" || model == "") {
		return "", clientSelectionFailure()
	}
	var selectedToken string
	var hasSelectedToken bool
	var endpoint string
	found, count := false, 0
	var providerErr error
	scanErr := snap.scanTable("providers", 129, func(row map[string]sqliteValue) (bool, error) {
		count++
		if count > 128 {
			providerErr = clientFormatFailure()
			return false, nil
		}
		if _, ok := row["id"].integer(); !ok {
			providerErr = clientFormatFailure()
			return false, nil
		}
		name, okName := row["name"].text()
		kind, okKind := row["kind"].text()
		enabledInt, okEnabled := row["enabled"].integer()
		if !okName || !okKind || !okEnabled || len(name) > 1024 || len(kind) > 64 {
			providerErr = clientFormatFailure()
			return false, nil
		}
		baseStr := ""
		if !row["base_url"].isNull() {
			baseBytes, ok := row["base_url"].blobOrTextBytes()
			if !ok || len(baseBytes) > 4096 {
				providerErr = clientFormatFailure()
				return false, nil
			}
			baseStr = string(baseBytes)
		}
		modelsStr := ""
		if !row["models_json"].isNull() {
			modelsBytes, ok := row["models_json"].blobOrTextBytes()
			if !ok || len(modelsBytes) > maxConfigBytes {
				providerErr = clientFormatFailure()
				return false, nil
			}
			modelsStr = string(modelsBytes)
		}
		if active != "" && name != selectedName {
			return true, nil
		}
		if enabledInt != 1 || !matchesPureTokensEndpoint(baseStr, "", "/", "/v1", "/v1/") {
			if active != "" {
				providerErr = clientSelectionFailure()
				return false, nil
			}
			return true, nil
		}
		if found {
			providerErr = credentialFailure("active_connection_ambiguous", "Octop has multiple matching saved connections; no API request was sent.", "")
			return false, nil
		}
		value, parseErr := parseClientJSON([]byte(modelsStr), false)
		declarations, isArray := value.([]any)
		if kind != "openai" || parseErr != nil || !isArray || len(declarations) == 0 || len(declarations) > 160 {
			providerErr = clientFormatFailure()
			return false, nil
		}
		eligible := false
		for _, raw := range declarations {
			declaration := jsonObject(raw)
			if declaration == nil || jsonString(declaration["id"]) == "" {
				providerErr = clientFormatFailure()
				return false, nil
			}
			enabledFlag, embedding := true, false
			for key, target := range map[string]*bool{"enabled": &enabledFlag, "embedding": &embedding} {
				if value, exists := declaration[key]; exists {
					flag, ok := value.(bool)
					if !ok {
						providerErr = clientFormatFailure()
						return false, nil
					}
					*target = flag
				}
			}
			if (model == "" || jsonString(declaration["id"]) == model) && enabledFlag && !embedding &&
				!strings.EqualFold(jsonString(declaration["task"]), "embedding") {
				eligible = true
			}
		}
		if !eligible {
			providerErr = clientSelectionFailure()
			return false, nil
		}
		if row["api_key"].isNull() {
			providerErr = clientFormatFailure()
			return false, nil
		}
		keyBytes, ok := row["api_key"].blobOrTextBytes()
		if !ok || len(keyBytes) > 16384 {
			providerErr = clientFormatFailure()
			return false, nil
		}
		selectedToken = string(keyBytes)
		clear(keyBytes)
		hasSelectedToken = true
		endpoint, found = baseStr, true
		return true, nil
	})
	if providerErr != nil {
		clearString(&selectedToken)
		return "", providerErr
	}
	if scanErr != nil {
		clearString(&selectedToken)
		return "", clientFormatFailure()
	}
	if !found {
		return "", clientSelectionFailure()
	}
	if !hasSelectedToken {
		return "", clientFormatFailure()
	}
	after, err := checkOctopDatabasePath(path)
	if err != nil || !os.SameFile(before, after) || snap.verifyStable() != nil {
		clearString(&selectedToken)
		return "", clientFormatFailure()
	}
	return strictInlineCredential(endpoint, selectedToken)
}
