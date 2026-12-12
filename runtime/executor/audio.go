package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const maxAudioInput = 8 << 20

var (
	errAudioAttachmentTooLarge         = errors.New("audio attachment exceeds 8 MiB limit")
	errAudioAttachmentPermissionDenied = errors.New("audio attachment permission denied")
)
const maxAudioOutput = 16 << 20
const maxAudioRequest = 64 << 10

//go:embed audio-profiles.json
var audioProfileJSON []byte

type audioProfile struct {
	ExecutorKind             string            `json:"executor_kind"`
	Model                    string            `json:"model"`
	Operation                string            `json:"operation"`
	Path                     string            `json:"path"`
	MaxInputCharacters       int               `json:"max_input_characters"`
	MaxInstructionCharacters int               `json:"max_instruction_characters"`
	Voices                   map[string]string `json:"voices"`
	SupportsInstruction      bool              `json:"supports_instruction"`
	SupportsScripts          bool              `json:"supports_scripts"`
	MaxScriptsCharacters     int               `json:"max_scripts_characters"`
	SupportsRoles            bool              `json:"supports_roles"`
	MaxRolesCharacters       int               `json:"max_roles_characters"`
	Formats                  []string          `json:"formats"`
	SpeedMin                 float64           `json:"speed_min"`
	SpeedMax                 float64           `json:"speed_max"`
	VolumeMin                float64           `json:"volume_min"`
	VolumeMax                float64           `json:"volume_max"`
	SampleRates              []int             `json:"sample_rates"`
	TextNormalizations       []string          `json:"text_normalizations"`
	SupportsPronunciationMap bool              `json:"supports_pronunciation_map"`
	MaxPronunciationMapBytes int               `json:"max_pronunciation_map_bytes"`
	SupportsHotwords         bool              `json:"supports_hotwords"`
	TranscriptFormats        []string          `json:"transcript_formats"`
	VoicePattern             string            `json:"voice_pattern"`
	Task                     string            `json:"task"`
	StreamFormat             string            `json:"stream_format"`
	DurationMin              float64           `json:"duration_min"`
	DurationMax              float64           `json:"duration_max"`
	DurationMilliseconds     bool              `json:"duration_milliseconds"`
	InstrumentalRequired     bool              `json:"instrumental_required"`
}

func audioProfiles() map[string]audioProfile {
	return audioProfilesFor(installedSkillsRoot())
}

func audioProfilesFor(profilesRoot string) map[string]audioProfile {
	var catalog struct {
		Models map[string]audioProfile `json:"models"`
	}
	if json.Unmarshal(audioProfileJSON, &catalog) != nil {
		return nil
	}
	if profilesRoot == "" || catalog.Models == nil {
		return catalog.Models
	}
	dir := filepath.Join(profilesRoot, "puretokens-audio", "references", "profiles")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return catalog.Models
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		body, err := readBoundedFile(filepath.Join(dir, entry.Name()), 256<<10)
		if err != nil {
			continue
		}
		var installed audioProfile
		if json.Unmarshal(body, &installed) == nil && validModelID(installed.Model) && entry.Name() == installed.Model+".json" {
			catalog.Models[installed.Model] = installed
		}
	}
	return catalog.Models
}

type audioGenerateRole struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

type audioGenerateScript struct {
	Speaker string `json:"speaker,omitempty"`
	Text    string `json:"text"`
}

type audioRequest struct {
	Operation         string                `json:"operation"`
	Model             string                `json:"model"`
	Input             string                `json:"input,omitempty"`
	Instruction       string                `json:"instruction,omitempty"`
	Roles             []audioGenerateRole   `json:"roles,omitempty"`
	Scripts           []audioGenerateScript `json:"scripts,omitempty"`
	Voice             string                `json:"voice,omitempty"`
	Speed             *float64              `json:"speed,omitempty"`
	Volume            *float64              `json:"volume,omitempty"`
	SampleRate        *int                  `json:"sample_rate,omitempty"`
	TextNormalization string                `json:"text_normalization,omitempty"`
	PronunciationMap  map[string]any        `json:"pronunciation_map,omitempty"`
	Hotwords          []string              `json:"hotwords,omitempty"`
	ResponseFormat    string                `json:"response_format,omitempty"`
	File              string                `json:"file,omitempty"`
	OutputDir         string                `json:"output_dir,omitempty"`
	DurationSeconds   *float64              `json:"duration_seconds,omitempty"`
	Instrumental      *bool                 `json:"instrumental,omitempty"`
}

type audioArtifact struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Bytes     int    `json:"bytes"`
	MediaType string `json:"media_type"`
}

type audioReceipt struct {
	OK                bool              `json:"ok"`
	Command           string            `json:"command"`
	Operation         string            `json:"operation,omitempty"`
	Model             string            `json:"model,omitempty"`
	SubmissionOutcome string            `json:"submission_outcome"`
	NextStep          string            `json:"next_step"`
	DeliveryStatus    string            `json:"delivery_status,omitempty"`
	Artifact          *audioArtifact    `json:"artifact,omitempty"`
	Result            map[string]string `json:"result,omitempty"`
	FailurePhase      string            `json:"failure_phase,omitempty"`
	LocalErrorCode    string            `json:"local_error_code,omitempty"`
	HTTPStatus        int               `json:"http_status,omitempty"`
	APIErrorCode      string            `json:"api_error_code,omitempty"`
	ErrorMessage      string            `json:"error_message,omitempty"`
	NextAction        string            `json:"next_action,omitempty"`
	Validation        *audioValidation  `json:"validation,omitempty"`
}

func audioFailure(outcome, phase, code, message string, status int) audioReceipt {
	if status < 100 || status > 599 {
		status = 0
	}
	return audioReceipt{Command: "audio", SubmissionOutcome: outcome, NextStep: "await_user",
		FailurePhase: phase, LocalErrorCode: code, HTTPStatus: status, ErrorMessage: message,
		NextAction: "Stop. Do not automatically repeat the POST, poll a media task, switch hosts or infer charges. Reattach an existing verified output if available; unknown results cannot be retrieved by this command."}
}

func readAudioRequestFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() || info.Size() > maxAudioRequest {
		return nil, errors.New("invalid audio request file")
	}
	return readBoundedFile(path, maxAudioRequest)
}

// Recheck an explicit artifact receipt locally before another attachment
// handoff. This command never resolves a credential or contacts an endpoint.
func runAudioVerify(output io.Writer, file string) error {
	fail := func() error {
		result := audioFailure("not_submitted", "validation", "audio_artifact_invalid",
			"The saved audio artifact no longer matches its receipt. Preserve existing files; do not generate again automatically.", 0)
		result.Command = "audio-verify"
		writeJSON(output, result)
		return errors.New("audio artifact verification failed")
	}
	if !filepath.IsAbs(file) {
		return fail()
	}
	data, err := readAudioRequestFile(file)
	if err != nil {
		return fail()
	}
	value, err := strictEvaluationJSON(data, maxAudioRequest)
	document, ok := value.(map[string]any)
	if err != nil || !ok || len(document) != 1 {
		return fail()
	}
	fields, ok := document["artifact"].(map[string]any)
	if !ok || len(fields) != 4 {
		return fail()
	}
	for _, key := range []string{"path", "sha256", "bytes", "media_type"} {
		if fields[key] == nil {
			return fail()
		}
	}
	encoded, _ := json.Marshal(fields)
	var artifact audioArtifact
	if json.Unmarshal(encoded, &artifact) != nil || !filepath.IsAbs(artifact.Path) ||
		artifact.Bytes < 1 || artifact.Bytes > maxAudioOutput || len(artifact.SHA256) != 64 {
		return fail()
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(artifact.Path)), ".")
	if (format != "mp3" && format != "wav") || audioMIME(format) != artifact.MediaType {
		return fail()
	}
	finishVerificationTiming := timingsForWriter(output).enter("verification")
	defer finishVerificationTiming()
	info, err := os.Lstat(artifact.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(artifact.Bytes) {
		return fail()
	}
	if _, err := os.Lstat(artifact.Path + ".incomplete"); !os.IsNotExist(err) {
		return fail()
	}
	input, err := os.Open(artifact.Path)
	if err != nil {
		return fail()
	}
	defer input.Close()
	opened, err := input.Stat()
	if err != nil || !sameAttachment(info, opened) {
		return fail()
	}
	bytes, err := io.ReadAll(io.LimitReader(input, maxAudioOutput+1))
	after, statErr := input.Stat()
	digest := sha256.Sum256(bytes)
	if err != nil || statErr != nil || !sameAttachment(opened, after) ||
		hex.EncodeToString(digest[:]) != artifact.SHA256 || !validAudioBytes(bytes, format) {
		return fail()
	}
	writeJSON(output, audioReceipt{OK: true, Command: "audio-verify", SubmissionOutcome: "not_submitted",
		NextStep: "deliver", DeliveryStatus: "downloaded", Artifact: &artifact})
	return nil
}

func decodeAudioRequest(data []byte) (audioRequest, error) {
	request := audioRequest{}
	value, err := strictEvaluationJSON(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), maxAudioRequest)
	fields, ok := value.(map[string]any)
	if err != nil || !ok {
		return request, audioIssue("request", "invalid_json", maxAudioRequest)
	}
	encoded, _ := json.Marshal(fields)
	if json.Unmarshal(encoded, &request) != nil {
		return request, audioIssue("request", "invalid_type", 0)
	}
	profile, ok := audioProfiles()[request.Model]
	if !ok || profile.ExecutorKind == "audio_task" {
		return request, audioIssue("model", "unsupported", 0)
	}
	if request.Operation != profile.Operation {
		return request, audioIssue("operation", "model_mismatch", 0)
	}
	allowed := map[string]bool{"operation": true, "model": true}
	switch request.Operation {
	case "speech":
		for _, key := range []string{"input", "voice", "response_format", "output_dir"} {
			allowed[key] = true
		}
		if profile.SpeedMin > 0 {
			allowed["speed"] = true
		}
		if profile.VolumeMin > 0 {
			allowed["volume"] = true
			if request.Volume != nil && (*request.Volume < profile.VolumeMin || *request.Volume > profile.VolumeMax) {
				return request, audioIssue("volume", "out_of_range", 0)
			}
		}
		if profile.SupportsInstruction {
			allowed["instruction"] = true
		}
		if strings.TrimSpace(request.Input) == "" {
			return request, audioIssue("input", "required", 0)
		}
		if utf8.RuneCountInString(request.Input) > profile.MaxInputCharacters {
			return request, audioIssue("input", "max_characters", profile.MaxInputCharacters)
		}
		if !validAudioVoice(profile, request.Voice) {
			return request, audioIssue("voice", "unsupported", 0)
		}
		if request.Speed != nil {
			if profile.SpeedMin == 0 {
				return request, audioIssue("speed", "unsupported", 0)
			}
			if *request.Speed < profile.SpeedMin || *request.Speed > profile.SpeedMax {
				return request, audioIssue("speed", "out_of_range", 0)
			}
		}
		if _, exists := fields["instruction"]; exists {
			if !profile.SupportsInstruction {
				return request, audioIssue("instruction", "unsupported", 0)
			}
			if strings.TrimSpace(request.Instruction) == "" {
				return request, audioIssue("instruction", "required", 0)
			}
			if utf8.RuneCountInString(request.Instruction) > 500 {
				return request, audioIssue("instruction", "max_characters", 500)
			}
		}
	case "generate", "music_sync":
		for _, key := range []string{"instruction", "response_format", "output_dir"} {
			allowed[key] = true
		}
		if profile.SupportsScripts {
			allowed["scripts"] = true
			if _, exists := fields["instruction"]; exists {
				if strings.TrimSpace(request.Instruction) == "" {
					return request, audioIssue("instruction", "required", 0)
				}
				if utf8.RuneCountInString(request.Instruction) > profile.MaxInstructionCharacters {
					return request, audioIssue("instruction", "max_characters", profile.MaxInstructionCharacters)
				}
			}
			if rawScripts, exists := fields["scripts"]; exists {
				items, ok := rawScripts.([]any)
				if !ok || len(items) == 0 {
					return request, audioIssue("scripts", "invalid_type", 0)
				}
				speakerLimit := profile.MaxRolesCharacters
				if speakerLimit <= 0 {
					speakerLimit = 500
				}
				scriptRunes := 0
				for _, entry := range items {
					obj, ok := entry.(map[string]any)
					if !ok || obj == nil {
						return request, audioIssue("scripts", "invalid_type", 0)
					}
					for key, val := range obj {
						if (key != "text" && key != "speaker") || val == nil {
							return request, audioIssue("scripts", "invalid_type", 0)
						}
					}
					textVal, ok := obj["text"].(string)
					if !ok || strings.TrimSpace(textVal) == "" {
						return request, audioIssue("scripts", "invalid_type", 0)
					}
					if speakerRaw, hasSpeaker := obj["speaker"]; hasSpeaker {
						speakerVal, ok := speakerRaw.(string)
						if !ok || strings.TrimSpace(speakerVal) == "" || utf8.RuneCountInString(speakerVal) > speakerLimit {
							return request, audioIssue("scripts", "invalid_type", 0)
						}
					}
					scriptRunes += utf8.RuneCountInString(textVal)
				}
				if scriptRunes > profile.MaxScriptsCharacters {
					return request, audioIssue("scripts", "max_characters", profile.MaxScriptsCharacters)
				}
			}
			if strings.TrimSpace(request.Instruction) == "" && len(request.Scripts) == 0 {
				return request, audioIssue("instruction", "required", 0)
			}
		} else {
			if strings.TrimSpace(request.Instruction) == "" {
				return request, audioIssue("instruction", "required", 0)
			}
			if utf8.RuneCountInString(request.Instruction) > profile.MaxInstructionCharacters {
				return request, audioIssue("instruction", "max_characters", profile.MaxInstructionCharacters)
			}
		}
		if profile.SupportsRoles {
			allowed["roles"] = true
			if rawRoles, exists := fields["roles"]; exists {
				items, ok := rawRoles.([]any)
				if !ok || len(items) == 0 {
					return request, audioIssue("roles", "invalid_type", 0)
				}
				roleRunes := 0
				for _, entry := range items {
					obj, ok := entry.(map[string]any)
					if !ok || obj == nil || len(obj) != 2 {
						return request, audioIssue("roles", "invalid_type", 0)
					}
					nameVal, hasName := obj["name"].(string)
					descVal, hasDesc := obj["description"].(string)
					if !hasName || !hasDesc || strings.TrimSpace(nameVal) == "" || strings.TrimSpace(descVal) == "" {
						return request, audioIssue("roles", "invalid_type", 0)
					}
					roleRunes += utf8.RuneCountInString(nameVal) + utf8.RuneCountInString(descVal)
				}
				if roleRunes > profile.MaxRolesCharacters {
					return request, audioIssue("roles", "max_characters", profile.MaxRolesCharacters)
				}
			}
		}
		if profile.SpeedMin > 0 {
			allowed["speed"] = true
			if request.Speed != nil && (math.IsNaN(*request.Speed) || math.IsInf(*request.Speed, 0) ||
				*request.Speed < profile.SpeedMin || *request.Speed > profile.SpeedMax) {
				return request, audioIssue("speed", "out_of_range", 0)
			}
		}
		if profile.VolumeMin > 0 {
			allowed["volume"] = true
			if request.Volume != nil && (math.IsNaN(*request.Volume) || math.IsInf(*request.Volume, 0) ||
				*request.Volume < profile.VolumeMin || *request.Volume > profile.VolumeMax) {
				return request, audioIssue("volume", "out_of_range", 0)
			}
		}
		if len(profile.SampleRates) > 0 {
			allowed["sample_rate"] = true
			if request.SampleRate != nil {
				supported := false
				for _, rate := range profile.SampleRates {
					if *request.SampleRate == rate {
						supported = true
						break
					}
				}
				if !supported {
					return request, audioIssue("sample_rate", "unsupported", 0)
				}
			}
		}
		if len(profile.TextNormalizations) > 0 {
			allowed["text_normalization"] = true
			if _, exists := fields["text_normalization"]; exists && !contains(profile.TextNormalizations, request.TextNormalization) {
				return request, audioIssue("text_normalization", "unsupported", 0)
			}
		}
		if profile.SupportsPronunciationMap {
			allowed["pronunciation_map"] = true
			if rawMap, exists := fields["pronunciation_map"]; exists {
				obj, ok := rawMap.(map[string]any)
				if !ok || obj == nil {
					return request, audioIssue("pronunciation_map", "invalid_type", 0)
				}
				encodedMap, err := json.Marshal(obj)
				limit := profile.MaxPronunciationMapBytes
				if limit <= 0 {
					limit = 4096
				}
				if err != nil || len(encodedMap) > limit {
					return request, audioIssue("pronunciation_map", "out_of_range", limit)
				}
			}
		}
		if profile.DurationMax > 0 {
			allowed["duration_seconds"] = true
			if request.DurationSeconds == nil || math.IsNaN(*request.DurationSeconds) || math.IsInf(*request.DurationSeconds, 0) ||
				*request.DurationSeconds < profile.DurationMin || *request.DurationSeconds > profile.DurationMax ||
				(profile.DurationMilliseconds && math.Round(*request.DurationSeconds*1000)/1000 != *request.DurationSeconds) {
				return request, audioIssue("duration_seconds", "out_of_range", 0)
			}
		}
		if profile.InstrumentalRequired {
			allowed["instrumental"] = true
			if request.Instrumental == nil {
				return request, audioIssue("instrumental", "required", 0)
			}
		}
	case "transcribe", "voice_change":
		allowed["file"] = true
		if request.Operation == "transcribe" {
			if profile.SupportsHotwords {
				allowed["hotwords"] = true
				for _, word := range request.Hotwords {
					if strings.TrimSpace(word) == "" {
						return request, audioIssue("hotwords", "invalid_type", 0)
					}
				}
			}
			if len(profile.TranscriptFormats) > 0 {
				allowed["response_format"] = true
				if _, exists := fields["response_format"]; exists && !contains(profile.TranscriptFormats, request.ResponseFormat) {
					return request, audioIssue("response_format", "unsupported", 0)
				}
			}
			if request.ResponseFormat == "" {
				request.ResponseFormat = "json"
			}
		}
		if !filepath.IsAbs(request.File) {
			return request, audioIssue("file", "absolute_path_required", 0)
		}
		if request.Operation == "voice_change" {
			for _, key := range []string{"voice", "response_format", "output_dir"} {
				allowed[key] = true
			}
			if !validAudioVoice(profile, request.Voice) {
				return request, audioIssue("voice", "unsupported", 0)
			}
		}
	default:
		return request, audioIssue("operation", "unsupported", 0)
	}
	for key, value := range fields {
		if !allowed[key] {
			return request, audioIssue("request", "undeclared_field", 0)
		}
		if value == nil {
			return request, audioIssue(key, "invalid_type", 0)
		}
	}
	if request.Operation != "transcribe" {
		if !filepath.IsAbs(request.OutputDir) {
			return request, audioIssue("output_dir", "absolute_path_required", 0)
		}
		if !contains(profile.Formats, request.ResponseFormat) {
			return request, audioIssue("response_format", "unsupported", 0)
		}
	}
	return request, nil
}

func validAudioVoice(profile audioProfile, voice string) bool {
	if profile.VoicePattern != "" {
		matched, err := regexp.MatchString(profile.VoicePattern, voice)
		return err == nil && matched
	}
	return profile.Voices[voice] != ""
}

// Preparation finishes before credential resolution or paid HTTP. Input bytes
// remain a bounded in-memory snapshot; the caller owns the original file.
func prepareAudioBody(request audioRequest) ([]byte, string, error) {
	if request.Operation != "transcribe" && request.Operation != "voice_change" {
		body := map[string]any{"model": request.Model, "response_format": request.ResponseFormat}
		if request.Operation == "speech" {
			body["input"], body["voice"] = request.Input, request.Voice
			if request.Speed != nil {
				body["speed"] = *request.Speed
			}
			if request.Volume != nil {
				body["volume"] = *request.Volume
			}
			if request.Instruction != "" {
				body["instruction"] = request.Instruction
			}
		} else {
			profile := audioProfiles()[request.Model]
			body["task"] = profile.Task
			if profile.StreamFormat != "" {
				body["stream_format"] = profile.StreamFormat
			}
			if request.Instruction != "" {
				body["instruction"] = request.Instruction
			}
			if len(request.Roles) > 0 {
				body["roles"] = request.Roles
			}
			if len(request.Scripts) > 0 {
				body["scripts"] = request.Scripts
			}
			if request.Speed != nil {
				body["speed"] = *request.Speed
			}
			if request.Volume != nil {
				body["volume"] = *request.Volume
			}
			if request.SampleRate != nil {
				body["sample_rate"] = *request.SampleRate
			}
			if request.TextNormalization != "" {
				body["text_normalization"] = request.TextNormalization
			}
			if request.PronunciationMap != nil {
				body["pronunciation_map"] = request.PronunciationMap
			}
			if request.DurationSeconds != nil {
				body["duration_seconds"] = *request.DurationSeconds
			}
			if request.Instrumental != nil {
				body["instrumental"] = *request.Instrumental
			}
		}
		data, err := json.Marshal(body)
		return data, "application/json", err
	}
	before, err := os.Lstat(request.File)
	if isCredentialPermissionError(err) {
		return nil, "", errAudioAttachmentPermissionDenied
	}
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 {
		return nil, "", errors.New("invalid audio attachment")
	}
	if before.Size() > maxAudioInput {
		return nil, "", errAudioAttachmentTooLarge
	}
	file, err := os.Open(request.File)
	if isCredentialPermissionError(err) {
		return nil, "", errAudioAttachmentPermissionDenied
	}
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !sameAttachment(before, opened) {
		return nil, "", errors.New("audio attachment changed")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxAudioInput+1))
	after, statErr := file.Stat()
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(request.File)), ".")
	if err != nil || statErr != nil || !sameAttachment(opened, after) || int64(len(data)) != opened.Size() || !validAudioBytes(data, format) {
		return nil, "", errors.New("invalid audio attachment")
	}
	if request.Operation == "voice_change" {
		body, err := json.Marshal(map[string]any{
			"model": request.Model, "voice": request.Voice, "response_format": request.ResponseFormat,
			"task": "voice_change", "stream_format": "audio",
			"audio": base64.StdEncoding.EncodeToString(data), "audio_format": format,
		})
		return body, "application/json", err
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", request.Model)
	formatRequest := request.ResponseFormat
	if formatRequest == "" {
		formatRequest = "json"
	}
	_ = writer.WriteField("response_format", formatRequest)
	if request.Hotwords != nil {
		hotwords, _ := json.Marshal(request.Hotwords)
		_ = writer.WriteField("hotwords", string(hotwords))
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="recording.`+format+`"`)
	header.Set("Content-Type", audioMIME(format))
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", err
	}
	if _, err = part.Write(data); err != nil {
		return nil, "", err
	}
	if err = writer.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), writer.FormDataContentType(), nil
}

func runAudioCommand(output io.Writer, svc service, host, file string) error {
	var data []byte
	var err error
	if filepath.IsAbs(file) {
		data, err = readAudioRequestFile(file)
	}
	request, decodeErr := decodeAudioRequest(data)
	fail := func(code, message string) error {
		writeJSON(output, audioFailure("not_submitted", "validation", code, message, 0))
		return errors.New("audio preparation failed")
	}
	if err != nil {
		return fail("audio_request_invalid", "Use one absolute UTF-8 request file with a reviewed audio model, operation and declared fields. No API request was sent.")
	}
	if decodeErr != nil {
		var issue *audioValidation
		if !errors.As(decodeErr, &issue) {
			issue = audioIssue("request", "invalid_json", maxAudioRequest)
		}
		result := audioFailure("not_submitted", "validation", "audio_request_invalid", issue.message(), 0)
		result.Validation = issue
		result.NextAction = "Correct only the identified request construction error before any POST. If correction changes the user's model, text, recording, voice, format, speed, duration, instrumental choice or request count, obtain that choice first; never truncate, replace or split silently. This receipt describes only this unsubmitted attempt."
		writeJSON(output, result)
		return errors.New("audio preparation failed")
	}
	body, contentType, err := prepareAudioBody(request)
	if err != nil {
		if errors.Is(err, errAudioAttachmentPermissionDenied) {
			return fail("audio_request_invalid", "The client sandbox or operating system denied read access to the specified recording; approve host execution or move the file to an accessible directory before retrying. No API request was sent.")
		}
		if errors.Is(err, errAudioAttachmentTooLarge) {
			return fail("audio_request_invalid", "The specified recording exceeds the 8 MiB audio upload limit; compress or split the recording under 8 MiB before retrying. No API request was sent.")
		}
		return fail("audio_request_invalid", "The specified recording is unavailable, changed, oversized or not a supported complete audio file. No API request was sent.")
	}
	// Reserve the writable output before any network request.
	var outputFile *os.File
	if request.Operation != "transcribe" {
		info, err := os.Stat(request.OutputDir)
		if err != nil || !info.IsDir() {
			return fail("audio_request_invalid", "Choose an existing absolute output directory. No API request was sent.")
		}
		outputFile, err = os.CreateTemp(request.OutputDir, ".puretokens-audio-part-*")
		if err != nil {
			return fail("audio_output_unavailable", "The output directory is not writable. No API request was sent.")
		}
		defer func() { outputFile.Close(); os.Remove(outputFile.Name()) }()
	}
	token, err := credentialForHostModel(host, request.Model)
	if err != nil {
		code, message, next := credentialFailureDetails(err)
		result := audioFailure("not_submitted", "validation", code, message, 0)
		result.NextAction = next
		writeJSON(output, result)
		return err
	}
	defer clearString(&token)
	svc.token = token
	return executeAudio(output, svc, request, body, contentType, outputFile)
}

func executeAudio(output io.Writer, svc service, request audioRequest, body []byte, contentType string, file *os.File) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	path := audioProfiles()[request.Model].Path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, svc.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+svc.token)
	req.Header.Set("Content-Type", contentType)
	if request.Operation == "transcribe" {
		req.Header.Set("Accept", "application/json")
	} else {
		req.Header.Set("Accept", audioMIME(request.ResponseFormat))
	}
	svc.support.beginRequest(http.MethodPost, path)
	finishRequestTiming := svc.timePhase("request")
	defer finishRequestTiming()
	response, err := fixedClient(svc.client).Do(req)
	svc.support.observeResponse(response)
	failure := func(outcome, phase, code, message string, status int, apiCode string, networkErr bool) error {
		result := audioFailure(outcome, phase, code, message, status)
		result.Operation, result.Model, result.APIErrorCode = request.Operation, request.Model, apiCode
		result.NextAction = mergeSyncFailureAction(apiCode, status, networkErr, result.NextAction)
		writeJSON(output, result)
		return errors.New("audio request did not complete")
	}
	if err != nil {
		return failure("unknown", "submission", "audio_request_failed", "The synchronous audio response was not received. Processing and charges are unknown.", 0, "", true)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
		outcome := "unknown"
		if readErr == nil && len(data) <= maxResponseBytes && response.StatusCode >= 400 && response.StatusCode < 500 {
			outcome = "rejected"
		}
		code, message := publicAPIError(sanitizeResponseJSON(data, svc.token))
		if message == "" {
			message = "The audio request did not return a verified result."
		}
		return failure(outcome, "submission", "audio_request_failed", message, response.StatusCode, code, false)
	}
	limit := maxAudioOutput
	if request.Operation == "transcribe" {
		limit = 128 << 10
	}
	data, readErr := io.ReadAll(io.LimitReader(response.Body, int64(limit)+1))
	finishRequestTiming()
	finishVerificationTiming := svc.timePhase("verification")
	defer finishVerificationTiming()
	invalid := func() error {
		return failure("unknown", "submission", "audio_response_invalid", "The audio response could not be verified. This does not prove that processing failed or that no charge occurred.", response.StatusCode, "", false)
	}
	if readErr != nil || len(data) > limit || len(data) == 0 {
		return invalid()
	}
	result := audioReceipt{OK: true, Command: "audio", Operation: request.Operation, Model: request.Model, SubmissionOutcome: "accepted"}
	if request.Operation == "transcribe" {
		mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
		if err != nil {
			return invalid()
		}
		var text string
		if request.ResponseFormat == "text" {
			if mediaType != "text/plain" || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
				return invalid()
			}
			text = string(data)
			if svc.token != "" {
				text = strings.ReplaceAll(text, svc.token, "[redacted credential]")
			}
		} else {
			if mediaType != "application/json" {
				return invalid()
			}
			if _, err := strictEvaluationJSON(data, limit); err != nil {
				return invalid()
			}
			sanitized := sanitizeResponseJSON(data, svc.token)
			var document map[string]any
			if json.Unmarshal(sanitized, &document) != nil || document["error"] != nil {
				return invalid()
			}
			var ok bool
			text, ok = document["text"].(string)
			if !ok {
				return invalid()
			}
		}
		if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 100000 {
			return invalid()
		}
		result.NextStep, result.Result = "done", map[string]string{"text": text}
	} else {
		mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
		if err != nil || (mediaType != audioMIME(request.ResponseFormat) && !(request.ResponseFormat == "wav" && mediaType == "audio/x-wav")) || !validAudioBytes(data, request.ResponseFormat) {
			return invalid()
		}
		if _, err = file.Write(data); err != nil {
			return failure("accepted", "content", "audio_output_unavailable", "Audio was received but could not be saved. Do not generate it again automatically.", response.StatusCode, "", false)
		}
		if err = file.Close(); err != nil {
			return failure("accepted", "content", "audio_output_unavailable", "Audio was received but could not be finalized.", response.StatusCode, "", false)
		}
		name := "puretokens-audio-" + strings.TrimPrefix(filepath.Base(file.Name()), ".puretokens-audio-part-") + "." + request.ResponseFormat
		destination := filepath.Join(request.OutputDir, name)
		if err := copyDownloadExclusive(file.Name(), destination); err != nil {
			return failure("accepted", "content", "audio_output_unavailable", "Audio was received but could not be finalized without overwriting a file.", response.StatusCode, "", false)
		}
		digest := sha256.Sum256(data)
		check, err := readBoundedFile(destination, maxAudioOutput)
		if err != nil || !bytes.Equal(check, data) {
			return failure("accepted", "content", "audio_output_unavailable", "The saved audio file could not be verified; do not regenerate automatically.", response.StatusCode, "", false)
		}
		result.Artifact = &audioArtifact{Path: destination, SHA256: hex.EncodeToString(digest[:]), Bytes: len(data), MediaType: audioMIME(request.ResponseFormat)}
		result.NextStep, result.DeliveryStatus = "deliver", "downloaded"
	}
	writeJSON(output, result)
	return nil
}
