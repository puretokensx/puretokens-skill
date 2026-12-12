package main

import "fmt"

// All fields originate in reviewed local validation, never caller field names,
// supplied values or server text. This object is not part of support exports.
type audioValidation struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
	Limit  int    `json:"limit,omitempty"`
}

func audioIssue(field, reason string, limit int) *audioValidation {
	return &audioValidation{Field: field, Reason: reason, Limit: limit}
}

func (issue *audioValidation) Error() string { return "audio request validation failed" }

func (issue *audioValidation) message() string {
	if issue.Reason == "max_characters" {
		return fmt.Sprintf("The %s field exceeds the limit of %d Unicode characters. No API request was sent.", issue.Field, issue.Limit)
	}
	if issue.Field == "voice" {
		return "The selected model requires a declared preset or an explicit permitted voice ID according to its installed profile. No API request was sent."
	}
	if issue.Field == "speed" {
		if issue.Reason == "unsupported" {
			return "Speech speed control is not supported by the selected model. Check its installed profile. No API request was sent."
		}
		return "Speech speed must be between 0.5 and 2. No API request was sent."
	}
	if issue.Field == "response_format" {
		return "The selected model does not support this audio output format. Use its installed profile. No API request was sent."
	}
	if issue.Field == "volume" {
		return "This model's speech volume must be between 0.1 and 2. No API request was sent."
	}
	if issue.Field == "hotwords" {
		return "Transcription hotwords must be a JSON array of nonempty strings for a supporting model. No API request was sent."
	}
	if issue.Field == "scripts" {
		return "Audio scripts must be a nonempty array of items with nonempty text (and optional speaker), within the model's total character limit. No API request was sent."
	}
	if issue.Field == "roles" {
		return "Audio roles must be a nonempty array of objects with nonempty name and description fields, within the model's total character limit. No API request was sent."
	}
	if issue.Field == "sample_rate" {
		return "The specified sample_rate is not supported by the selected model. Check its installed profile. No API request was sent."
	}
	if issue.Field == "text_normalization" {
		return "The specified text_normalization mode is not supported by the selected model. Check its installed profile. No API request was sent."
	}
	if issue.Field == "pronunciation_map" {
		return "The pronunciation_map field must be a JSON object within the model's byte size limit. No API request was sent."
	}
	return fmt.Sprintf("The %s field failed local validation (%s). Use the selected audio profile and declared request fields. No API request was sent.", issue.Field, issue.Reason)
}
