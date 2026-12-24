// Pure Tokens API executor is the small, self-contained process used by the
// installable Skills. It intentionally has no dependency on Node, Python,
// MCP, a proxy, or a background service.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

const (
	apiOrigin              = "https://api.puretokensx.com"
	maxConfigBytes         = 1 << 20
	maxResponseBytes       = 2 << 20
	maxImageBytes    int64 = 50 << 20
	maxVideoBytes    int64 = 512 << 20
	maxImageCount          = 8
)

var executorVersion = "0.18.7"
var executorSourceSHA256 = "unbuilt"

var semverPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

var defaultHostLookup = defaultHostFromExecutable

func readDefaultHostFromFile(path string) string {
	body, err := readBoundedFile(path, 64<<10)
	if err != nil {
		return ""
	}
	var meta struct {
		DefaultHost string `json:"defaultHost"`
	}
	if json.Unmarshal(body, &meta) != nil {
		return ""
	}
	if !unifiedHostIDPattern.MatchString(meta.DefaultHost) {
		return ""
	}
	return meta.DefaultHost
}

func defaultHostFromExecutable() string {
	exe, err := os.Executable()
	if err != nil || !filepath.IsAbs(exe) {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && filepath.IsAbs(resolved) {
		exe = resolved
	}
	return readDefaultHostFromFile(filepath.Join(filepath.Dir(exe), "runtime.json"))
}

func resolvedExecutorVersion() string {
	if exe, err := os.Executable(); err == nil && filepath.IsAbs(exe) {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil && filepath.IsAbs(resolved) {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		for _, candidate := range []string{
			filepath.Join(dir, "runtime.json"),
			filepath.Join(dir, "..", "manifest.json"),
		} {
			if body, err := readBoundedFile(candidate, 64<<10); err == nil {
				var meta struct {
					Version string `json:"version"`
				}
				if json.Unmarshal(body, &meta) == nil && semverPattern.MatchString(meta.Version) {
					return meta.Version
				}
			}
		}
	}
	return executorVersion
}

const imageInitialPollDelay = 5 * time.Second
const initTimeout = 20 * time.Second

type attachment struct {
	Field             string `json:"field"`
	Path              string `json:"path"`
	snapshot          os.FileInfo
	snapshotDigest    [sha256.Size]byte
	hasSnapshotDigest bool
}

type taskRequest struct {
	MediaOperation         string `json:"media_operation,omitempty"`
	Index                  int    `json:"index,omitempty"`
	TaskStatus             string `json:"task_status,omitempty"`
	OriginalOperation      string `json:"original_operation,omitempty"`
	RetryNotBefore         string `json:"retry_not_before,omitempty"`
	ReconciliationRequired bool   `json:"reconciliation_required,omitempty"`
	WaitWindowsCompleted   int    `json:"wait_windows_completed,omitempty"`
	route                  string
	referenceSchema        *parameterSchema

	Kind           string         `json:"kind"`
	Operation      string         `json:"operation"`
	Model          string         `json:"model"`
	Prompt         string         `json:"prompt"`
	TaskID         string         `json:"task_id"`
	Parameters     map[string]any `json:"parameters,omitempty"`
	Attachments    []attachment   `json:"attachments,omitempty"`
	RequestedCount int            `json:"requested_count"`
	OutputDir      string         `json:"output_dir"`
	Poll           *pollRequest   `json:"poll,omitempty"`
}

type pollRequest struct {
	MaxStatusReads    int  `json:"max_status_reads"`
	DeadlineSecs      int  `json:"deadline_seconds"`
	WaitUntilComplete bool `json:"wait_until_complete,omitempty"`
}

type receipt struct {
	SubmissionID         string             `json:"submission_id,omitempty"`
	DownloadLink         *imageDownloadLink `json:"download_link,omitempty"`
	Validation           *mediaValidation   `json:"validation,omitempty"`
	RequestedCount       int                `json:"requested_count,omitempty"`
	Parameters           map[string]any     `json:"parameters,omitempty"`
	SubmissionOutcome    string             `json:"submission_outcome,omitempty"`
	DownloadedPaths      []string           `json:"downloaded_paths,omitempty"`
	DownloadedIndexes    []int              `json:"downloaded_indexes,omitempty"`
	DeliveryStatus       string             `json:"delivery_status,omitempty"`
	LocalErrorCode       string             `json:"local_error_code,omitempty"`
	OriginalOperation    string             `json:"original_operation,omitempty"`
	RetryNotBefore       string             `json:"retry_not_before,omitempty"`
	ExpiresAt            string             `json:"expires_at,omitempty"`
	RecordPath           string             `json:"record_path,omitempty"`
	DeliveredIndexes     []int              `json:"delivered_indexes,omitempty"`
	WaitWindowsCompleted int                `json:"wait_windows_completed,omitempty"`
	WaitUntilComplete    bool               `json:"wait_until_complete,omitempty"`
	TypicalDurationSecs  int                `json:"typical_duration_seconds,omitempty"`
	WaitOutcome          string             `json:"wait_outcome,omitempty"`
	NextStep             string             `json:"next_step,omitempty"`
	FailureCategory      string             `json:"failure_category,omitempty"`
	FailureSource        string             `json:"failure_source,omitempty"`
	RedeliveryIndex      *int               `json:"redelivery_index,omitempty"`
	DeliveryMethod       string             `json:"delivery_method,omitempty"`
	DeliveryMethods      map[int]string     `json:"delivery_methods,omitempty"`
	NextCommand          []string           `json:"next_command,omitempty"`
	AfterHandoffCommand  []string           `json:"after_handoff_command,omitempty"`
	NextRequest          map[string]any     `json:"next_request,omitempty"`
	taskFailureConfirmed bool
	recordedFailure      *taskFailure

	OK                     bool   `json:"ok"`
	Kind                   string `json:"kind,omitempty"`
	Operation              string `json:"operation,omitempty"`
	Model                  string `json:"model,omitempty"`
	TaskID                 string `json:"task_id,omitempty"`
	Status                 string `json:"status,omitempty"`
	ReconciliationRequired bool   `json:"reconciliation_required,omitempty"`
	FailurePhase           string `json:"failure_phase,omitempty"`
	HTTPStatus             int    `json:"http_status,omitempty"`
	APIErrorCode           string `json:"api_error_code,omitempty"`
	ErrorMessage           string `json:"error_message,omitempty"`
	NextAction             string `json:"next_action,omitempty"`
	RetryAfterSecs         int    `json:"retry_after_seconds,omitempty"`
}

type initReceipt struct {
	OK                   bool     `json:"ok"`
	Command              string   `json:"command"`
	ExecutorVersion      string   `json:"executor_version"`
	ConfigurationStatus  string   `json:"configuration_status"`
	APIRequestExecuted   bool     `json:"api_request_executed"`
	CredentialVerified   bool     `json:"credential_verified"`
	APIIdentityConfirmed bool     `json:"api_identity_confirmed"`
	HTTPStatus           int      `json:"http_status,omitempty"`
	Message              string   `json:"message"`
	NextAction           string   `json:"next_action"`
	UsageExamples        []string `json:"usage_examples"`
}

type service struct {
	submissionID    string
	imageHandoff    bool
	offlineProfiles bool
	imageProfiles   map[string]modelProfile
	imageSnapshots  map[string]attachment
	profilesRoot    string
	host            string

	deliveryMethod          string
	baseURL                 string
	client                  *http.Client
	token                   string
	connectionID            string
	authProfile             string
	downloadTimeout         time.Duration
	downloadResponseTimeout time.Duration
	downloadIdleTimeout     time.Duration
	musicFormat             string
	imageFormat             string
	allowSVG                bool
	tailFrame               bool
	enableDirectUpload      bool
	tailFrameTaskID         string
	now                     func() time.Time
	wait                    func(context.Context, time.Duration) bool
	parentCtx               context.Context
	downloadProofs          map[string]downloadProof
	localRecoveryOnly       bool
	support                 *supportReceiptWriter
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		// Every expected failure is emitted by run as exactly one sanitized
		// receipt. Never append a second receipt that could make callers think a
		// request was repeated or had a different outcome.
		os.Exit(1)
	}
}

func run(args []string, input io.Reader, output io.Writer) error {
	if len(args) == 2 && args[0] == "operations-receipt" && args[1] == "installed" {
		dispatchOperationsReceipt("installed")
		return nil
	}
	// Session snapshots are local host artifacts. This command never reads a
	// connection, opens a network request or creates a media task.
	if len(args) > 0 && args[0] == "session-compress" {
		return runSessionCompression(args[1:], input, output)
	}
	if len(args) == 1 && args[0] == "--build-info" {
		writeJSON(output, map[string]string{"version": resolvedExecutorVersion(), "source_sha256": executorSourceSHA256})
		return nil
	}
	if len(args) == 1 && args[0] == "--version" {
		_, err := fmt.Fprintln(output, resolvedExecutorVersion())
		return err
	}
	// Public group names never require a host connection, credential adapter,
	// installed profile, or inference request.
	if len(args) > 0 && args[0] == "auth" {
		return runUnifiedAuthCommand(args[1:], input, output)
	}
	if len(args) > 0 && args[0] == "model-groups" {
		return runModelGroupsCommand(args[1:], output)
	}
	if len(args) >= 2 && args[0] == "models" {
		for _, a := range args[1:] {
			if a == "--groups" {
				filtered := make([]string, 0, len(args)-2)
				for _, item := range args[1:] {
					if item != "--groups" {
						filtered = append(filtered, item)
					}
				}
				return runModelGroupsCommand(filtered, output)
			}
		}
	}
	if len(args) > 0 && (args[0] == "install-inventory" || args[0] == "install-verify" || args[0] == "install-inspect" || args[0] == "install-repair-verify" || args[0] == "install-transaction-verify") {
		return runInstallationGuard(args, output)
	}
	support := &supportReceiptWriter{output: output, timings: newCommandTimings()}
	defer func() { dispatchOperationsReceipt(support.operationsEvent) }()
	output = support
	if len(args) < 1 {
		writeReceipt(output, validationFailure("Choose init, doctor, connection, balance, models, model-groups, evaluate, audio, audio-verify, embedding, rerank, session-compress, preflight, submit, status, wait, content, download-link, resume, redeliver or delivered."))
		return errors.New("missing command")
	}

	command := args[0]
	support.command = command
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	host := flags.String("host", "", "")
	requestFile := flags.String("request", "", "")
	recordFile := flags.String("record", "", "")
	index := flags.Int("index", 0, "")
	outputDir := flags.String("output-dir", "", "")
	deliveryMethod := flags.String("method", "", "")
	dryRun := flags.Bool("dry-run", false, "")
	deleteRequest := flags.Bool("delete-request", false, "")
	compact := flags.Bool("compact", false, "")
	metrics := flags.String("metrics", "", "")
	var options productionOptions
	if productionCommand(command) {
		options.register(flags, command)
	}
	parseErr := flags.Parse(args[1:])
	if (command == "image-review-input" || command == "image-review") && *metrics != "" {
		return localStop(output, "invalid_options")
	}
	if parseErr == nil && (isOneStepCommand(command) || command == "image-batch" || command == "resume" || command == "delivered" || productionCommand(command)) {
		support.compact = *compact
		if *metrics != "" {
			if !filepath.IsAbs(*metrics) || filepath.Clean(*metrics) == filepath.Clean(*requestFile) || filepath.Clean(*metrics) == filepath.Clean(*recordFile) {
				parseErr = errors.New("invalid metrics destination")
			} else {
				f, err := os.OpenFile(*metrics, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					parseErr = err
				} else {
					support.metrics = f
					defer f.Close()
				}
			}
		}
	} else if *compact || *metrics != "" {
		parseErr = errors.New("unsupported output options")
	}
	if productionCommand(command) {
		if parseErr != nil || len(flags.Args()) != 0 {
			return localStop(output, "invalid_options")
		}
		svc := service{baseURL: apiOrigin, client: &http.Client{Timeout: 90 * time.Second, CheckRedirect: rejectRedirect}, profilesRoot: installedSkillsRoot(), host: *host, support: support, enableDirectUpload: true}
		support.host = *host
		return options.run(command, flags, *outputDir, *dryRun, input, output, svc)
	}
	if parseErr == nil && *host == "" && command != "delivered" {
		if fallback := defaultHostLookup(); fallback != "" {
			*host = fallback
		}
	}
	support.host = *host
	if parseErr != nil || (*host == "" && command != "delivered") || len(flags.Args()) != 0 {
		message := "Identify the current host and use supported command options before starting the request."
		if isRetrievalCommand(command) {
			writeJSON(output, retrievalFailure(command, "not_submitted", "validation", command+"_request_invalid", message, 0))
		} else if command == "evaluate" {
			writeJSON(output, evaluationFailure("not_submitted", "validation", "evaluation_request_invalid", message, 0))
		} else if command == "audio" || command == "audio-verify" {
			result := audioFailure("not_submitted", "validation", "audio_request_invalid", message, 0)
			result.Command = command
			writeJSON(output, result)
		} else {
			writeReceipt(output, validationFailure(message))
		}
		return errors.New("invalid command")
	}
	isOneStep := isOneStepCommand(command)
	isBatch := command == "image-batch"
	isTask := isOneStep || command == "submit" || command == "status" || command == "wait" || command == "content" || command == "download-link" || command == "resume" || command == "redeliver" || command == "delivered" || command == "preflight"
	if !isTask && !isBatch && command != "init" && command != "doctor" && command != "connection" && command != "balance" && command != "models" && command != "evaluate" && command != "audio" && command != "audio-verify" && !isRetrievalCommand(command) {
		writeReceipt(output, validationFailure("Choose image, image-batch, video, generate, resume, audio, evaluate, embedding, rerank, session-compress, models, balance, doctor, init, connection, preflight, submit, status, wait, content, redeliver or delivered."))
		return errors.New("unknown command")
	}
	if command == "evaluate" || command == "audio" || command == "audio-verify" || isRetrievalCommand(command) {
		unsupportedOption := false
		flags.Visit(func(option *flag.Flag) {
			if option.Name != "host" && option.Name != "request" && option.Name != "delete-request" {
				unsupportedOption = true
			}
		})
		if unsupportedOption || (*deleteRequest && *requestFile == "") {
			if isRetrievalCommand(command) {
				writeJSON(output, retrievalFailure(command, "not_submitted", "validation", command+"_request_invalid",
					"This synchronous command accepts only --host, --request and optional --delete-request. No API request was sent.", 0))
			} else if command == "audio" || command == "audio-verify" {
				result := audioFailure("not_submitted", "validation", "audio_request_invalid",
					"Audio accepts only --host, --request and optional --delete-request; task polling and recovery flags do not apply. No API request was sent.", 0)
				result.Command = command
				writeJSON(output, result)
			} else {
				writeJSON(output, evaluationFailure("not_submitted", "validation", "evaluation_request_invalid",
					"Evaluation accepts only --host, --request and optional --delete-request; media task and delivery options do not apply. No API request was sent.", 0))
			}
			return errors.New("incompatible synchronous command options")
		}
	}
	if isBatch {
		unsupportedOption := false
		flags.Visit(func(option *flag.Flag) {
			if option.Name != "host" && option.Name != "request" && option.Name != "delete-request" && option.Name != "output-dir" && option.Name != "dry-run" && option.Name != "metrics" && option.Name != "compact" {
				unsupportedOption = true
			}
		})
		if unsupportedOption || (*deleteRequest && *requestFile == "") {
			writeJSON(output, imageBatchValidationFailure("image-batch accepts only --host, --request, --output-dir, optional --dry-run, and optional --delete-request. No API request was sent.", nil))
			return errors.New("incompatible image-batch command options")
		}
	}
	if !isBatch && ((*deleteRequest && *requestFile == "") || (*recordFile != "" && (!isTask || command == "preflight")) || (*dryRun && !isOneStep) || (*index != 0 && (*recordFile == "" || (command != "content" && command != "download-link" && command != "delivered" && command != "redeliver"))) || (*outputDir != "" && !isOneStep && (*recordFile == "" || (command != "content" && command != "redeliver" && command != "resume"))) || (command == "delivered" && !validDeliveryMethod(*deliveryMethod)) || (*deliveryMethod != "" && command != "delivered") || (command == "download-link" && *outputDir != "") || ((command == "resume" || command == "redeliver" || command == "delivered") && *recordFile == "") || (*recordFile != "" && *requestFile != "" && command != "submit" && !isOneStep) || (!isTask && command != "models" && command != "evaluate" && command != "audio" && command != "audio-verify" && !isRetrievalCommand(command) && *requestFile != "")) {
		writeReceipt(output, validationFailure("Use --request for media JSON (with optional --delete-request), --record for same-task recovery, --output-dir for one-step media/resume/content, --dry-run only with image/video/generate, and explicit --method (attached, rendered_inline or path_presented) with delivered. Never submit into an existing record."))
		return errors.New("incompatible command options")
	}
	if *deleteRequest && *requestFile != "" {
		if info, err := os.Lstat(*requestFile); err == nil && info.Mode().IsRegular() {
			defer os.Remove(*requestFile)
		}
	}
	svc := service{baseURL: apiOrigin, client: &http.Client{Timeout: 90 * time.Second, CheckRedirect: rejectRedirect}, profilesRoot: installedSkillsRoot(), host: *host, deliveryMethod: *deliveryMethod, support: support, enableDirectUpload: true}
	if isRetrievalCommand(command) {
		return runRetrievalCommand(output, svc, *host, command, *requestFile)
	}
	if command == "evaluate" {
		return runEvaluationCommand(output, svc, *host, *requestFile)
	}
	if command == "audio-verify" {
		return runAudioVerify(output, *requestFile)
	}
	if command == "audio" {
		return runAudioCommand(output, svc, *host, *requestFile)
	}
	if *requestFile != "" {
		data, err := readBoundedFile(*requestFile, maxResponseBytes)
		if err != nil || !json.Valid(data) {
			if isBatch {
				writeJSON(output, imageBatchValidationFailure("The request file must contain one readable JSON object; no API request was sent.", nil))
			} else {
				writeReceipt(output, validationFailure("The request file must contain one readable JSON object; no API request was sent."))
			}
			return errors.New("invalid request file")
		}
		input = bytes.NewReader(data)
	}
	var request taskRequest
	var loadedRecord taskRecord
	hasLoadedRecord := false
	if isTask {
		if *recordFile != "" && command != "submit" && !isOneStep {
			record, err := loadTaskRecord(*recordFile)
			if err != nil {
				writeReceipt(output, validationFailure("The task record could not be read. Recover the original receipt; do not submit again."))
				return err
			}
			loadedRecord = record
			hasLoadedRecord = true
			request = record.request()
		} else {
			var err error
			request, err = decodeTaskRequest(input)
			if err != nil {
				writeReceipt(output, validationFailure("A complete media request JSON is required; no API request was sent."))
				return err
			}
		}
		if isOneStep && (command == "image" || command == "video") && request.Kind == "" {
			request.Kind = command
		}
		if command == "status" || command == "wait" || command == "content" || command == "download-link" || command == "resume" || command == "redeliver" || command == "delivered" {
			request.Operation = "continue"
		}
	}
	if isOneStep && *dryRun {
		svc.offlineProfiles = true
		return executeOneStepMedia(command, *recordFile, *outputDir, request, true, output, svc)
	}
	if isTask && isTaskAudio(request.Kind) && (*recordFile == "" || command == "submit" || isOneStep) {
		if err := validateTaskRequest(request); err != nil {
			writeReceipt(output, validationFailure("The asynchronous audio request is invalid; no API request was sent."))
			return err
		}
		if command == "submit" || command == "preflight" || isOneStep {
			if err := prepareProfileRequest(&request, svc); err != nil {
				writeReceipt(output, validationFailure(err.Error()))
				return err
			}
		}
	}
	// Legacy or unsubmitted records have no safe remote recovery handle.
	if isTask && hasLoadedRecord && request.TaskID == "" && !loadedRecord.canLookupSubmission(command) {
		svc.localRecoveryOnly = true
		return executeRecordedTask(command, *recordFile, request, *index, *outputDir, output, svc)
	}
	if command == "delivered" || command == "redeliver" {
		return executeRecordedTask(command, *recordFile, request, *index, *outputDir, output, svc)
	}
	// Recorded terminal tasks need only local artifact/failure evidence recovery.
	// Do not make these local paths depend on a still-valid host credential.
	if (command == "resume" || command == "wait") && *recordFile != "" && (terminalSuccess(request.TaskStatus) || terminalFailure(request.TaskStatus)) && !request.ReconciliationRequired {
		svc.localRecoveryOnly = true
		return executeRecordedTask(command, *recordFile, request, *index, *outputDir, output, svc)
	}
	if isBatch {
		return executeImageBatch(*outputDir, input, *dryRun, output, svc)
	}
	var token, connectionID, authProfile string
	var err error
	if isTask {
		if hasLoadedRecord {
			token, connectionID, authProfile, err = credentialForModelConnection(*host, "", loadedRecord.AuthProfile)
		} else {
			token, connectionID, authProfile, err = credentialForModelConnection(*host, request.Model, "")
		}
	} else {
		token, connectionID, err = credentialForConnection(*host)
	}
	if err != nil {
		if command == "init" {
			writeJSON(output, initCredentialFailure(err))
			return err
		}
		if command == "doctor" {
			return executeDoctorCredentialFailure(output, svc, *host, err)
		}
		status, message, next := credentialFailureDetails(err)
		result := receipt{}
		if isTask {
			if !validTaskID(request.TaskID) {
				request.TaskID = ""
			}
			result = taskReceipt(request, request.TaskID, request.TaskStatus)
		}
		writeReceipt(output, mergeFailure(result, receipt{FailurePhase: "validation", LocalErrorCode: status, ErrorMessage: message, NextAction: next}))
		return err
	}
	defer clearString(&token)
	svc.token = token
	svc.connectionID = connectionID
	svc.authProfile = authProfile
	if connectionID != "" && authProfile == "" && isTask && command != "preflight" && *recordFile == "" {
		writeReceipt(output, validationFailure("This mapped connection requires an explicit task record for media submission and continuation. Preserve any existing task; never submit a replacement to create a record."))
		return errors.New("mapped task record required")
	}
	if isOneStep {
		return executeOneStepMedia(command, *recordFile, *outputDir, request, *dryRun, output, svc)
	}
	if command == "resume" && *outputDir != "" {
		return executeUnifiedResume(*recordFile, *outputDir, output, svc)
	}
	if *recordFile != "" {
		return executeRecordedTask(command, *recordFile, request, *index, *outputDir, output, svc)
	}
	if isTask {
		data, _ := json.Marshal(request)
		input = bytes.NewReader(data)
	}
	switch command {
	case "init":
		return executeInit(output, svc)
	case "doctor":
		return executeDoctor(output, svc, *host)
	case "connection":
		return executeReadOnly(output, svc, "/v1", "connection")
	case "balance":
		return executeBalance(output, svc)
	case "models":
		if *requestFile == "" {
			input = nil
		}
		return executeModelQuery(output, svc, input)
	case "preflight":
		return executePreflight(output, svc, request)
	case "submit":
		return executeTask(input, output, svc)
	case "status", "wait", "content", "download-link":
		return executeExistingTask(command, input, output, svc)
	default:
		writeReceipt(output, validationFailure("This command is unavailable."))
		return errors.New("unavailable command")
	}
}

func executeInit(output io.Writer, svc service) error {
	return executeInitContext(context.Background(), output, svc)
}

func executeInitContext(parent context.Context, output io.Writer, svc service) error {
	// Identity and authentication share one budget, including response bodies.
	ctx, cancel := context.WithTimeout(parent, initTimeout)
	defer cancel()
	result := initReceipt{Command: "init", ExecutorVersion: resolvedExecutorVersion(), ConfigurationStatus: "unverified", UsageExamples: usageExamples()}
	body, status, _, code, _, err := svc.request(ctx, http.MethodGet, "/v1", nil, "")
	result.APIRequestExecuted = true
	result.HTTPStatus = status
	if err != nil {
		if status > 0 {
			result.ConfigurationStatus = "api_response_unreadable"
			result.Message = "The fixed API responded, but its identity response could not be read safely."
			result.NextAction = "Check the network path to Pure Tokens, then run init again."
		} else {
			result.ConfigurationStatus = "api_network_unavailable"
			result.Message = "The fixed Pure Tokens API could not be reached from this host session."
			result.NextAction = "Check this host's network permission and connection, then run init again."
		}
		writeJSON(output, result)
		return errors.New("init API request failed")
	}
	if status < 200 || status >= 300 {
		result.ConfigurationStatus = "api_identity_rejected"
		result.Message = "The fixed Pure Tokens API rejected the identity check."
		result.NextAction = "The public identity check did not confirm the API. Try this read-only check later or contact Pure Tokens support; do not infer that the credential is invalid."
		if action := apiErrorAction(code, status); action != "" && status != 401 && status != 403 {
			result.NextAction = action + " Run init again only when requested."
		}
		writeJSON(output, result)
		return errors.New("init connection check failed")
	}
	var identity map[string]any
	if json.Unmarshal(body, &identity) != nil {
		result.ConfigurationStatus = "api_identity_unreadable"
		result.Message = "The fixed Pure Tokens API returned an unreadable identity response."
		result.NextAction = "Run init again in a new host session."
		writeJSON(output, result)
		return errors.New("init identity unreadable")
	}
	statusValue, _ := identity["status"].(string)
	name, _ := identity["name"].(string)
	basePath, _ := identity["base_url"].(string)
	if statusValue == "ok" && name == "Pure Tokens API" && basePath == "/v1" {
		result.APIIdentityConfirmed = true
		authBody, authStatus, _, authCode, _, authErr := svc.request(ctx, http.MethodGet, "/v1/media/models", nil, "")
		authObject, authDecodeErr := readAPIObject(authBody)
		_, catalogOK := authObject["data"].([]any)
		if authErr != nil || authStatus != http.StatusOK || authDecodeErr != nil || !catalogOK {
			result.ConfigurationStatus = "credential_unverified"
			result.HTTPStatus = authStatus
			result.Message = "The public API is reachable, but credential authentication was not confirmed."
			result.NextAction = "The catalog check could not confirm authentication. Try this read-only check later; an unreadable or unavailable catalog does not prove the credential is invalid."
			if action := apiErrorAction(authCode, authStatus); action != "" {
				result.NextAction = action + " Run init again only when requested."
			}
			writeJSON(output, result)
			return errors.New("credential authentication unconfirmed")
		}
		result.OK = true
		result.CredentialVerified = true
		result.ConfigurationStatus = "verified"
		result.Message = "The current host can reach the fixed Pure Tokens API."
		if svc.host == "qoder" {
			result.Message = "The configured Pure Tokens connection can reach the fixed API. This does not identify the connection selected for the current chat."
		}
		if svc.host == "zcode" {
			result.Message = "The enabled ZCode Pure Tokens connection can reach the fixed API. This does not identify the model or connection selected for the current chat."
		}
		result.NextAction = "Use Pure Tokens Skills directly if already available in this conversation. Otherwise follow this host's loading controls and open a new conversation only when required. Connection verification does not verify Skill loading or attachment delivery."
	} else {
		result.ConfigurationStatus = "api_identity_unconfirmed"
		result.Message = "The fixed Pure Tokens API did not return a confirmable identity."
		result.NextAction = "The public identity response was not confirmable. Try the read-only check later or contact Pure Tokens support; do not infer a credential or balance problem."
	}
	writeJSON(output, result)
	if !result.OK {
		return errors.New("init identity unconfirmed")
	}
	return nil
}

func initCredentialFailure(err error) initReceipt {
	status, message, nextAction := credentialFailureDetails(err)
	return initReceipt{
		Command:             "init",
		ExecutorVersion:     resolvedExecutorVersion(),
		ConfigurationStatus: status,
		Message:             message,
		NextAction:          nextAction,
		UsageExamples:       usageExamples(),
	}
}

func usageExamples() []string {
	return []string{
		"Generate an image: create an image of a misty mountain lake at sunrise.",
		"Choose an image model: name an exact model from the installed image profiles for a product illustration.",
		"Generate multiple variants: ask for image variations using a model and count declared by its installed profile.",
		"Generate a video: create a 5-second cinematic shot of a paper boat on a river.",
		"Use a reference: use the attached image as the first frame or visual reference, and say which role you intend.",
		"Check current models: ask which Pure Tokens image/video models and operations are currently available.",
		"Check balance: ask for the current Pure Tokens balance.",
		"Update Skills: ask to update Pure Tokens Skills and follow the returned host loading instructions only when needed.",
	}
}

func credentialForHost(host string) (string, error) {
	// A host adapter must only inspect its exact documented effective
	// connection files. It must not scan the home directory or fall back to a
	// random environment variable, because that could send an unrelated key to
	// the fixed Pure Tokens endpoint.
	// Read the active host's own effective configuration first so manual edits,
	// CC Switch, and Switch's standard Apply always reflect live client state.
	// Fall back to the unified per-host connection file (~/.puretokens/connections/<host>.json)
	// only when the host has no native record or adapter (never overriding a
	// non-Pure-Tokens switch, conflict, or malformed host config).
	token, err := resolveHostNativeCredential(host)
	if err == nil {
		return token, nil
	}
	if unifiedFallbackEligible(err) {
		if unifiedToken, handled, uerr := tryUnifiedSwitchConnection(host); handled {
			return unifiedToken, uerr
		}
	}
	return "", err
}

func resolveHostNativeCredential(host string) (string, error) {
	switch host {
	case "qwen-code", "codebuddy-code", "copilot-cli", "factory-droid", "mimo-coder", "paseo":
		return credentialFromSwitchCLI(host)
	case "codex":
		return credentialFromCodex()
	case "claude-code":
		return credentialFromClaudeCode()
	case "claude-desktop":
		return credentialFromClaudeDesktop()
	case "dsh-desktop":
		return credentialFromDSHDesktop()
	case "deepseek-harness":
		return credentialFromDeepSeekHarness()
	case "minimax-code":
		return credentialFromMiniMaxCode()
	case "minimax-code-cli":
		return credentialFromMiniMaxCodeCLI()
	case "oh-my-pi":
		return credentialFromOhMyPi()
	case "trae":
		return credentialFromTrae()
	case "kimi-code", "qoder", "pi":
		return credentialFromNewHost(host)
	case "hermes", "evox", "vscode", "octop":
		return credentialFromFileClient(host)
	case "zcode":
		return credentialFromZCode()
	case "gemini-cli":
		return credentialFromGeminiCLI()
	case "workbuddy":
		return credentialFromWorkBuddy()
	case "grok-build":
		return credentialFromGrokBuild()
	case "opencode":
		return credentialFromOpenCode()
	default:
		return "", credentialFailure("host_credential_adapter_unavailable", "This host has no supported managed connection record for API requests.", "Use a supported host with a configured Pure Tokens connection, then run init again.")
	}
}

func readBoundedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := io.LimitReader(file, limit+1)
	data, err := io.ReadAll(reader)
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("configuration exceeds supported size")
	}
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), nil
}

func executeReadOnly(output io.Writer, svc service, path string, command string) error {
	body, status, retryAfter, apiCode, apiMessage, err := svc.request(context.Background(), http.MethodGet, path, nil, "")
	if err != nil || status < 200 || status >= 300 {
		result := apiFailure("submission", status, retryAfter, apiCode, apiMessage, "The read-only API request did not complete. Check network access or offer a later query; do not infer a credential problem.")
		if command == "connection" {
			// Public identity errors cannot diagnose the user's credential.
			result.NextAction = "The public identity check did not confirm the API. Offer a later read-only check or contact Pure Tokens support; this check does not verify credentials, balance or model permission."
			writeJSON(output, result)
		} else {
			writeReceipt(output, result)
		}
		return errors.New("read-only request failed")
	}
	payload, decodeErr := readAPIObject(body)
	if decodeErr != nil {
		writeReceipt(output, receipt{OK: false, FailurePhase: "submission", HTTPStatus: status, ErrorMessage: "The API returned an unreadable response.", NextAction: "Try again in a new host session."})
		return errors.New("invalid json")
	}
	// The command result is retained as JSON, but no host configuration or
	// credential is added to it. The calling Skill selects its user-visible
	// subset from the API response.
	var visible any = payload
	if command == "models" {
		if _, ok := payload["data"].([]any); !ok {
			writeReceipt(output, validationFailure("The API did not return a readable model catalog."))
			return errors.New("invalid catalog")
		}
		visible = projectCatalog(payload)
	}
	if command == "connection" {
		original := jsonObject(payload)
		basePath := ""
		if original["base_url"] == "/v1" {
			basePath = "/v1"
		}
		visible = map[string]any{"status": safePublicString(jsonString(original["status"])), "name": safePublicString(jsonString(original["name"])), "base_url": basePath, "credential_verified": false}
	}
	writeJSON(output, map[string]any{"ok": true, "command": command, "result": visible})
	return nil
}

func executeTask(input io.Reader, output io.Writer, svc service) error {
	request, err := decodeTaskRequest(input)
	if err != nil {
		writeReceipt(output, validationFailure("The media request is incomplete or invalid; no API request was sent."))
		return err
	}
	if err := validateTaskRequest(request); err != nil {
		var attErr *attachmentValidationError
		if errors.As(err, &attErr) {
			failure := validationFailure(attErr.message)
			if attErr.nextAction != "" {
				failure.NextAction = attErr.nextAction
			}
			writeReceipt(output, failure)
			return err
		}
		writeReceipt(output, validationFailure("The requested model operation or attachment input is invalid; no API request was sent."))
		return err
	}
	if request.Operation == "continue" {
		result := taskReceipt(request, request.TaskID, continuationStatus(request.TaskStatus))
		return pollAndDeliver(output, svc, request, result)
	}

	if err := prepareProfileRequest(&request, svc); err != nil {
		writeReceipt(output, mediaRequestFailure(request, err))
		return err
	}
	return executePreparedTask(output, svc, request)
}

// The record path and ordinary submit path share this single POST entrance.
// All profile validation must finish before creating a submission record.
func executePreparedTask(output io.Writer, svc service, request taskRequest) error {
	var (
		path        string
		contentType string
		body        io.Reader
		err         error
		directOK    bool
	)
	finishPrepare := func() {}
	if len(request.Attachments) > 0 {
		finishPrepare = svc.measure("attachments")
		defer finishPrepare()
	}
	path, contentType, body, directOK, err = tryDirectUploadRequestBody(context.Background(), svc, request)
	if err != nil {
		writeReceipt(output, attachmentPreparationFailure(request, err))
		return err
	}
	if !directOK {
		path, contentType, body, err = taskRequestBody(request)
		if err != nil {
			if errors.Is(err, errVideoTooLargeUncompressed) {
				writeReceipt(output, mergeFailure(taskReceipt(request, "", ""), videoTooLargeFailure()))
				return err
			}
			writeReceipt(output, attachmentPreparationFailure(request, err))
			return err
		}
	}
	if closer, ok := body.(io.Closer); ok {
		defer closer.Close()
	}
	finishPrepare()
	endSubmit := svc.measure("submission")
	response, status, retryAfter, apiCode, apiMessage, err := svc.request(context.Background(), http.MethodPost, path, body, contentType)
	endSubmit()
	taskID, state, reconciliationRequired, identityCode := parseKindTaskIdentity(request.Kind, response, true)
	uncertain := err != nil || status >= 500 || status == http.StatusRequestTimeout || (status >= 200 && status < 300 && identityCode != "")
	if uncertain && svc.submissionID != "" && retryAfter == 0 && (err == nil || errors.Is(err, errAPIResponseUnreadable) || isInterruptedTransfer(err)) {
		// The lookup must not replace evidence about the failed submission.
		recovery := svc
		recovery.support = nil
		if recovered := recovery.lookupImageSubmission(svc.submissionID, request.Model); recovered != "" {
			taskID, state, reconciliationRequired, identityCode = recovered, "pending", false, ""
			status, err = http.StatusOK, nil
		}
	}
	if err != nil || status < 200 || status >= 300 {
		result := mergeFailure(taskReceipt(request, "", ""), withTransportFailure(apiFailure("submission", status, retryAfter, apiCode, apiMessage, "Review the returned error before changing this request."), err))
		result.SubmissionOutcome = "rejected"
		if status == 400 && err == nil && apiCode == "request_body_incomplete" {
			result.SubmissionOutcome = "not_submitted"
		} else if uncertain || (status >= 300 && status < 400) {
			result.SubmissionOutcome = "unknown"
			// guideFailure appends the unknown-submission boundary without
			// replacing the actionable local transport diagnosis.
		}
		if status >= 200 && status < 300 && errors.Is(err, errAPIResponseUnreadable) {
			result = mergeFailure(result, taskIdentityFailure("submission", "task_response_unreadable", status))
		}
		writeReceipt(output, withRetry(result, retryAfter, svc.clock()))
		return errors.New("submission failed")
	}

	if identityCode != "" {
		result := mergeFailure(taskReceipt(request, "", ""), taskIdentityFailure("submission", identityCode, status))
		result.SubmissionOutcome = "unknown"
		writeReceipt(output, withRetry(result, retryAfter, svc.clock()))
		return errors.New("task id missing")
	}
	acceptedAt := svc.clock()
	result := taskReceipt(request, taskID, state)
	result = withRetry(result, retryAfter, acceptedAt)
	result.SubmissionOutcome = "accepted"
	result.ReconciliationRequired = reconciliationRequired
	if reconciliationRequired {
		result.OK = false
		result.FailurePhase = "status"
		result.ErrorMessage = "The task requires server-side reconciliation before its result can be confirmed."
		result.NextAction = "Keep this task ID and ask the user before continuing the same task. Do not submit a replacement task."
		writeReceipt(output, result)
		return errors.New("task reconciliation required")
	}
	if terminalFailure(state) {
		result.taskFailureConfirmed = true
		result.OK = false
		result.FailurePhase = "submission"
		result.APIErrorCode, result.ErrorMessage = publicAPIError(response)
		if result.ErrorMessage == "" {
			result.ErrorMessage = "The API returned a failed task state."
		}
		result.NextAction = "Review the task error before creating a new request."
		writeReceipt(output, result)
		return errors.New("initial failed state")
	}
	if !terminalSuccess(state) && state != "pending" && state != "queued" && state != "processing" && state != "running" && state != "in_progress" {
		result.Status = "unknown"
		result.OK = false
		result.FailurePhase = "status"
		result.ErrorMessage = "The API returned an unsupported initial task state."
		result.NextAction = "Keep this task ID and query the same task later; do not resubmit."
		writeReceipt(output, result)
		return errors.New("unknown initial state")
	}
	// Return the accepted task immediately: no polling or downloads hide its ID.
	if terminalSuccess(state) {
		if exp := parseTaskExpiresAt(response); exp != "" {
			result.ExpiresAt = exp
		}
		result.NextAction = "Download the completed task with content, one index at a time."
	} else {
		if request.Kind == "image" && result.RetryNotBefore == "" {
			// Persist the initial wait once, anchored to the accepted response.
			// Existing receipts/records already carry this timestamp across
			// commands. Do not label our local delay as a server Retry-After.
			result.RetryNotBefore = acceptedAt.Add(imageInitialPollDelay).UTC().Format(time.RFC3339Nano)
		} else if request.Kind == "video" {
			if typical := videoTypicalDurationSeconds(request.Model, svc.profilesRoot); typical > 0 {
				result.TypicalDurationSecs = typical
				if result.RetryNotBefore == "" {
					initialSecs := min(30, max(10, typical/12))
					result.RetryNotBefore = acceptedAt.Add(time.Duration(initialSecs) * time.Second).UTC().Format(time.RFC3339Nano)
				}
			}
		}
		result.NextAction = "Keep this task ID and retry_not_before. Use wait or status for this same task; never submit it again."
	}
	writeReceipt(output, result)
	return nil
}

func decodeTaskRequest(input io.Reader) (taskRequest, error) {
	var request taskRequest
	decoder := json.NewDecoder(io.LimitReader(input, maxResponseBytes))
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return taskRequest{}, err
	}
	typed := json.NewDecoder(bytes.NewReader(raw))
	typed.DisallowUnknownFields()
	if err := typed.Decode(&request); err != nil {
		return taskRequest{}, err
	}
	if isTaskAudio(request.Kind) {
		value, err := strictEvaluationJSON(raw, 64<<10)
		fields, ok := value.(map[string]any)
		if err != nil || !ok {
			return taskRequest{}, errors.New("invalid music JSON")
		}
		for key, v := range fields {
			if v == nil || !contains([]string{"kind", "operation", "model", "prompt", "parameters", "attachments", "output_dir", "poll", "media_operation", "task_id", "task_status", "requested_count", "original_operation", "index", "wait_windows_completed", "reconciliation_required", "retry_not_before"}, key) {
				return taskRequest{}, errors.New("invalid music field")
			}
		}
	}
	// Do not wait for EOF on a terminal pipe after the complete JSON object.
	// --request is preferred; reject additional content already buffered.
	buffered, _ := io.ReadAll(decoder.Buffered())
	if len(bytes.TrimSpace(buffered)) != 0 {
		return taskRequest{}, errors.New("task input must contain exactly one JSON object")
	}
	return request, nil
}

func validateTaskRequest(request taskRequest) error {
	return validateWithSnapshots(request, nil)
}
func validateWithSnapshots(request taskRequest, snapshots map[string]attachment) error {
	if request.Kind != "image" && request.Kind != "video" && !isTaskAudio(request.Kind) {
		return errors.New("invalid kind")
	}
	if request.Kind == "music" {
		if err := validateMusicRequest(request); err != nil {
			return err
		}
	}
	if request.Kind == "audio_task" {
		if err := validateAsyncAudioRequest(request); err != nil {
			return err
		}
	}
	if request.Operation != "generate" && request.Operation != "edit" && request.Operation != "continue" {
		return errors.New("invalid operation")
	}
	if request.RequestedCount < 0 || request.RequestedCount > maxImageCount {
		return errors.New("invalid requested count")
	}
	if request.Poll != nil && request.Poll.WaitUntilComplete && request.Kind != "video" && !isTaskAudio(request.Kind) {
		return errors.New("wait_until_complete applies only to video and asynchronous audio")
	}
	if request.WaitWindowsCompleted < 0 || request.WaitWindowsCompleted > maxPossibleAutoWaitWindows(request.Kind) {
		return errors.New("invalid wait progress")
	}
	if request.Operation != "continue" && request.OutputDir != "" {
		info, err := os.Stat(request.OutputDir)
		if err != nil || !info.IsDir() {
			return errors.New("invalid output directory")
		}
	}
	if request.Operation == "continue" {
		if !validTaskID(request.TaskID) || len(request.Attachments) != 0 {
			return errors.New("invalid continuation")
		}
		if request.RetryNotBefore != "" {
			if _, err := time.Parse(time.RFC3339, request.RetryNotBefore); err != nil {
				return errors.New("invalid retry time")
			}
		}
		return nil
	}
	if request.TaskID != "" || request.TaskStatus != "" || request.OriginalOperation != "" || request.RetryNotBefore != "" || request.ReconciliationRequired || request.Index != 0 || request.WaitWindowsCompleted != 0 {
		return errors.New("new submissions cannot contain existing-task metadata")
	}
	if strings.TrimSpace(request.Model) == "" || (strings.TrimSpace(request.Prompt) == "" && !reviewedVideoAllowsEmptyPrompt(request) && !reviewedKlingAllowsNativePrompt(request) && !reviewedWanAllowsNativePrompt(request)) {
		return errors.New("missing model or prompt")
	}

	limit := attachmentLimit(request.Kind)
	limitMiB := limit >> 20
	var total int64
	for i, attachment := range request.Attachments {
		if attachment.Field == "" || !filepath.IsAbs(attachment.Path) {
			return errors.New("attachment must have a field and absolute path")
		}
		info, err := os.Stat(attachment.Path)
		if isCredentialPermissionError(err) {
			return &attachmentValidationError{
				message:    "The client sandbox or operating system denied read access to the attachment file; no API request was sent.",
				nextAction: "Approve host/unsandboxed command execution for puretokens-api (or place the reference file in an accessible workspace directory) and retry.",
			}
		}
		if err != nil || !info.Mode().IsRegular() {
			return &attachmentValidationError{
				message:    "The attachment file does not exist or is not readable; no API request was sent.",
				nextAction: "Check that the attachment file exists and is readable in this session, then retry.",
			}
		}
		if info.Size() < 1 {
			return &attachmentValidationError{
				message:    "The attachment file is empty; no API request was sent.",
				nextAction: "Choose a non-empty media file before retrying.",
			}
		}
		if info.Size() > limit {
			return &attachmentValidationError{
				message:    fmt.Sprintf("The attachment exceeds the %d MiB size limit for %s requests; no API request was sent.", limitMiB, request.Kind),
				nextAction: fmt.Sprintf("Compress or resize the file under %d MiB before retrying, or provide a public HTTPS URL instead.", limitMiB),
			}
		}
		total += info.Size()
		if total > limit {
			return &attachmentValidationError{
				message:    fmt.Sprintf("The combined attachments exceed the %d MiB request size limit for %s requests; no API request was sent.", limitMiB, request.Kind),
				nextAction: fmt.Sprintf("Reduce attachment count or compress files so total size stays under %d MiB, or provide public HTTPS URLs instead.", limitMiB),
			}
		}
		if attachment.snapshot != nil && !sameAttachment(attachment.snapshot, info) {
			return errors.New("attachment changed after validation")
		}
		request.Attachments[i].snapshot = info
	}
	if len(request.Attachments) > 0 && snapshots != nil {
		// Reuse a batch-local snapshot only during offline validation. Every actual
		// transport opens and verifies its own descriptors against this digest.
		for i, a := range request.Attachments {
			previous, ok := snapshots[a.Path]
			if !ok {
				files, e := openAttachments(taskRequest{Kind: request.Kind, Attachments: []attachment{a}})
				if e != nil {
					return e
				}
				previous = a
				previous.snapshot = files[0].info
				previous.hasSnapshotDigest = true
				previous.snapshotDigest = files[0].digest
				closeAttachments(files)
				snapshots[a.Path] = previous
			}
			if !sameAttachment(a.snapshot, previous.snapshot) || a.hasSnapshotDigest && a.snapshotDigest != previous.snapshotDigest {
				return errors.New("attachment changed after validation")
			}
			request.Attachments[i].snapshotDigest = previous.snapshotDigest
			request.Attachments[i].hasSnapshotDigest = true
		}
		return nil
	}
	if len(request.Attachments) > 0 {
		files, err := openAttachments(request)
		if err != nil {
			return err
		}
		defer closeAttachments(files)
		for i, file := range files {
			request.Attachments[i].snapshot = file.info
			request.Attachments[i].snapshotDigest = file.digest
			request.Attachments[i].hasSnapshotDigest = true
		}
	}
	return nil
}

func attachmentLimit(kind string) int64 {
	if isTaskAudio(kind) {
		return maxMusicBytes
	}
	if kind == "image" {
		return maxImageBytes
	}
	return maxVideoBytes
}

func taskRequestBody(request taskRequest) (string, string, io.Reader, error) {
	if len(request.Attachments) > 0 && (reviewedMediaPolicies()[request.Model].LocalFileEncoding == "data_url" || (request.MediaOperation == "masked_image_edit" && reviewedMediaPolicies()[request.Model].LocalMaskEncoding == "data_url")) {
		return typedImageRequestBody(request)
	}
	if request.Kind == "audio_task" {
		return asyncAudioRequestBody(request)
	}
	if request.Kind == "music" {
		return musicRequestBody(request)
	}
	path := endpointFor(request)
	if len(request.Attachments) == 0 {
		payload := map[string]any{"model": request.Model, "prompt": request.Prompt}
		for key, value := range request.Parameters {
			if key == "model" || key == "prompt" || key == "async" {
				return "", "", nil, errors.New("reserved parameter")
			}
			payload[key] = value
		}
		if request.Kind == "image" {
			payload["async"] = true
		}
		encoded, err := json.Marshal(payload)
		return path, "application/json", bytes.NewReader(encoded), err
	}

	fields := map[string]string{"model": request.Model, "prompt": request.Prompt}
	if request.Kind == "image" {
		fields["async"] = "true"
	}
	for key, value := range request.Parameters {
		if key == "model" || key == "prompt" || key == "async" {
			return "", "", nil, errors.New("reserved parameter")
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", "", nil, err
		}
		if text, ok := value.(string); ok {
			fields[key] = text
		} else {
			fields[key] = string(encoded)
		}
	}
	files, err := openAttachments(request)
	if err != nil {
		return "", "", nil, err
	}
	type preparedVideo struct {
		path string
		mime string
		name string
	}
	preparedVideos := make([]preparedVideo, len(request.Attachments))
	cleanupPreparedVideos := func() {
		for _, pv := range preparedVideos {
			if pv.path != "" {
				_ = os.Remove(pv.path)
			}
		}
	}
	for i, attachment := range request.Attachments {
		if request.Kind != "video" || strings.HasPrefix(files[i].mimeType, "image/") || !isVideoAttachmentExt(attachment.Path) {
			continue
		}
		effectiveSize := files[i].info.Size()
		if effectiveSize > videoOptimizeMinBytes {
			if tmpPath, vidMIME, vidName, newSize, ok := maybeOptimizeReferenceVideo(attachment.Path, effectiveSize, files[i].mimeType, filepath.Base(attachment.Path)); ok {
				preparedVideos[i] = preparedVideo{path: tmpPath, mime: vidMIME, name: vidName}
				effectiveSize = newSize
			}
		}
		if effectiveSize > videoMaxUncompressedBytes {
			cleanupPreparedVideos()
			closeAttachments(files)
			return "", "", nil, errVideoTooLargeUncompressed
		}
	}
	reader, writerPipe := io.Pipe()
	writer := multipart.NewWriter(writerPipe)
	contentType := writer.FormDataContentType()
	go func() {
		defer writerPipe.Close()
		defer closeAttachments(files)
		defer cleanupPreparedVideos()
		for key, value := range fields {
			if err := writer.WriteField(key, value); err != nil {
				_ = writerPipe.CloseWithError(err)
				return
			}
		}
		for i, attachment := range request.Attachments {
			partName := filepath.Base(attachment.Path)
			partMIME := files[i].mimeType
			var optimizedVideoPath string
			if preparedVideos[i].path != "" {
				optimizedVideoPath = preparedVideos[i].path
				partMIME = preparedVideos[i].mime
				partName = preparedVideos[i].name
			}
			header := make(textproto.MIMEHeader)
			header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": attachment.Field, "filename": partName}))
			header.Set("Content-Type", partMIME)
			part, err := writer.CreatePart(header)
			if err == nil {
				if optimizedVideoPath != "" {
					var vf *os.File
					vf, err = os.Open(optimizedVideoPath)
					if err == nil {
						_, err = io.Copy(part, vf)
						_ = vf.Close()
					}
				} else {
					err = files[i].copyTo(part)
				}
			}
			if err != nil {
				_ = writerPipe.CloseWithError(err)
				return
			}
		}
		if err := writer.Close(); err != nil {
			_ = writerPipe.CloseWithError(err)
		}
	}()
	return path, contentType, reader, nil
}

func endpointFor(request taskRequest) string {
	if request.route != "" {
		return request.route
	}
	if request.Kind == "image" {
		if request.Operation == "edit" {
			return "/v1/images/edits"
		}
		return "/v1/images/generations"
	}
	if request.Operation == "edit" {
		return "/v1/videos/edits"
	}
	return "/v1/videos"
}

func pollAndDeliver(output io.Writer, svc service, request taskRequest, result receipt) error {
	policy := pollingPolicy(request.Kind, request.Poll)
	windowEnd := svc.clock().Add(time.Duration(policy.deadline) * time.Second)
	baseCtx := svc.parentCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	sigCtx, stopSignals := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	ctx, cancel := context.WithTimeout(sigCtx, time.Duration(policy.deadline)*time.Second)
	defer cancel()
	if request.ReconciliationRequired || terminalFailure(result.Status) || terminalSuccess(result.Status) {
		return finishKnownTask(output, result)
	}
	deferred := false
	for read := 0; read < policy.maxReads; read++ {
		delay := time.Duration(policy.delays[min(read, len(policy.delays)-1)]) * time.Second
		if result.RetryNotBefore != "" {
			delay = retryDelay(result.RetryNotBefore, svc.clock())
		}
		if !svc.waitFor(ctx, delay) {
			deferred = true
			break
		}
		result.RetryNotBefore = ""
		result.RetryAfterSecs = 0
		body, status, retry, code, message, err := svc.request(ctx, http.MethodGet, statusPath(request.Kind, result.TaskID), nil, "")
		if err != nil || status < 200 || status >= 300 {
			if sigCtx.Err() != nil {
				break
			}
			failure := withTransportFailure(apiFailure("status", status, retry, code, message, "Keep this task ID. Continue this same task when the API is available; do not resubmit."), err)
			if status >= 200 && status < 300 && errors.Is(err, errAPIResponseUnreadable) {
				failure = taskIdentityFailure("status", "task_response_unreadable", status)
			}
			result = withRetry(mergeFailure(result, failure), retry, svc.clock())
			if status == 429 && retry > 0 && read+1 < policy.maxReads {
				continue
			}
			writeReceipt(output, result)
			return errors.New("status read failed")
		}
		result = clearTaskFailure(result)
		result, err = applyTaskStatus(result, body, status)
		result = withRetry(result, retry, svc.clock())
		if err != nil {
			writeReceipt(output, result)
			return err
		}
		if terminalSuccess(result.Status) {
			result.NextAction = "Use content for this task, one index at a time, then attach each downloaded file to the conversation."
			writeReceipt(output, result)
			return nil
		}
	}
	if sigCtx.Err() != nil {
		result = mergeFailure(result, receipt{
			FailurePhase:   "status",
			LocalErrorCode: "api_request_cancelled",
			ErrorMessage:   "The foreground wait command was interrupted before completion. The task ID and wait budget are preserved.",
			NextAction:     "Continue this same task with resume or wait; do not submit again.",
		})
		writeReceipt(output, result)
		return errors.New("wait interrupted")
	}
	if !result.OK {
		result.OK = false
		result.FailurePhase = "status"
		result.NextAction = "Wait until retry_not_before, then continue this same task. The automatic wait window ended; do not submit again."
		if result.ErrorMessage == "" {
			result.ErrorMessage = "The API requested a wait longer than the remaining automatic wait window."
		}
		writeReceipt(output, result)
		return errors.New("retry exceeds wait window")
	}
	// A bounded foreground wait ending is not a task or network failure.
	// Persist a saturated counter so a host can continue once automatically,
	// without resetting its budget at every receipt/record handoff.
	limit := requestAutoWaitWindows(request, svc.profilesRoot)
	result.WaitWindowsCompleted = min(limit, result.WaitWindowsCompleted+1)
	result.WaitOutcome = "window_ended"
	result.NextAction = "The task is still processing. Continue this same task in the active foreground session if delivery is still requested; do not submit again."
	if result.WaitWindowsCompleted >= limit {
		result.NextAction = "The task is still processing after the automatic wait windows. Keep its ID and ask whether to continue later; do not submit again."
	}
	remainingRetry := retryDelay(result.RetryNotBefore, svc.clock())
	if remainingRetry > 0 && (deferred || remainingRetry >= windowEnd.Sub(svc.clock())) {
		result.WaitOutcome = "retry_deferred"
		result.NextAction = "The task is still processing. Preserve retry_not_before and offer continuation at that time; the remaining wait does not fit this foreground window. Do not submit again."
	}
	writeReceipt(output, result)
	return nil
}

func waitContext(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	if deadline, ok := ctx.Deadline(); ok && time.Now().Add(delay).After(deadline) {
		return false
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

type pollPolicy struct {
	maxReads int
	deadline int
	delays   []int
}

// waitWindowSeconds keeps one foreground invocation below the common 120-second
// host command default (for example Claude Code and OpenCode), including
// process start and credential resolution before the window begins.
const waitWindowSeconds = 90

const (
	defaultImageAutoWaitWindows = 3
	defaultVideoAutoWaitWindows = 7
	maxExtendedAutoWaitWindows  = 10
)

func autoWaitWindows(kind string) int {
	if kind == "video" || isTaskAudio(kind) {
		return defaultVideoAutoWaitWindows
	}
	return defaultImageAutoWaitWindows
}

func maxPossibleAutoWaitWindows(kind string) int {
	if kind == "video" || isTaskAudio(kind) {
		return maxExtendedAutoWaitWindows
	}
	return defaultImageAutoWaitWindows
}

func effectiveAutoWaitWindows(kind, model string, waitUntilComplete bool, profilesRoot string) int {
	base := autoWaitWindows(kind)
	if !waitUntilComplete || (kind != "video" && !isTaskAudio(kind)) {
		return base
	}
	typical := 240
	if kind == "video" {
		if d := videoTypicalDurationSeconds(model, profilesRoot); d > 0 {
			typical = d
		}
	}
	windows := (typical*3 + waitWindowSeconds - 1) / waitWindowSeconds
	if windows < base {
		windows = base
	}
	if windows > maxExtendedAutoWaitWindows {
		windows = maxExtendedAutoWaitWindows
	}
	return windows
}

func requestAutoWaitWindows(request taskRequest, profilesRoot string) int {
	waitAll := request.Poll != nil && request.Poll.WaitUntilComplete
	return effectiveAutoWaitWindows(request.Kind, request.Model, waitAll, profilesRoot)
}

func pollingPolicy(kind string, override *pollRequest) pollPolicy {
	// Fresh images carry their initial delay in retry_not_before. A continued
	// image with no remaining delay can be checked immediately, then every 3s.
	policy := pollPolicy{maxReads: 30, deadline: waitWindowSeconds, delays: []int{0, 3}}
	if kind == "video" || isTaskAudio(kind) {
		policy = pollPolicy{maxReads: 4, deadline: waitWindowSeconds, delays: []int{5, 15, 25, 35}}
	}
	if override != nil {
		if override.MaxStatusReads > 0 && override.MaxStatusReads <= policy.maxReads {
			policy.maxReads = override.MaxStatusReads
		}
		if override.DeadlineSecs > 0 && override.DeadlineSecs <= policy.deadline {
			policy.deadline = override.DeadlineSecs
		}
	}
	return policy
}

func deliverTask(output io.Writer, svc service, request taskRequest, result receipt) error {
	if request.Kind == "image" {
		svc.imageFormat, _ = request.Parameters["output_format"].(string)
		svc.allowSVG = taskAllowsSVG(request)
	}
	// One file per invocation allows the host to hand it off before the next read.
	if request.OutputDir == "" || !filepath.IsAbs(request.OutputDir) {
		writeReceipt(output, mergeFailure(result, validationFailure("Choose an existing absolute output directory for the media file.")))
		return errors.New("output directory required")
	}
	if info, err := os.Stat(request.OutputDir); err != nil || !info.IsDir() {
		result = mergeFailure(result, validationFailure("The output directory is missing or unavailable. Choose an existing output directory, then retrieve this same task."))
		result.LocalErrorCode = "output_directory_unavailable"
		writeReceipt(output, result)
		return errors.New("output directory unavailable")
	}
	if request.Kind == "image" && request.RequestedCount == 0 {
		result = mergeFailure(result, validationFailure("The original image count is unknown. Recover requested_count from the original submission receipt or task record before downloading."))
		result.LocalErrorCode = "original_count_unknown"
		writeReceipt(output, result)
		return errors.New("unknown image count")
	}
	if !validOutputIndex(request, request.Index) {
		writeReceipt(output, mergeFailure(result, validationFailure("Choose a valid zero-based content index.")))
		return errors.New("invalid index")
	}
	if isTaskAudio(request.Kind) {
		svc.musicFormat, _ = request.Parameters["response_format"].(string)
		if request.Kind == "audio_task" {
			svc.musicFormat = asyncAudioFormat(request.Model)
		}
	}
	if request.Kind == "video" && request.Index == 1 {
		svc.tailFrame = true
		svc.tailFrameTaskID = result.TaskID
	}
	destination, status, retry, code, message, err := svc.download(context.Background(), contentPath(request.Kind, result.TaskID, request.Index), artifactKind(request.Kind, request.Index), request.OutputDir)
	if err != nil {
		failure := contentFailure(err, status, retry, code, message)
		writeReceipt(output, withRetry(mergeFailure(result, failure), retry, svc.clock()))
		return err
	}
	result.DownloadedPaths = []string{destination}
	result.DownloadedIndexes = []int{request.Index}
	result.DeliveryStatus = "downloaded_awaiting_host_delivery"
	result.Status = "completed"
	result = withRetry(result, retry, svc.clock())
	result.NextAction = "Attach this local file to the user. Download the next missing index only after handing off this file. Keep outputs only as requested by the user."
	writeReceipt(output, result)
	return nil
}

func statusPath(kind, id string) string {
	if kind == "audio_task" {
		return "/v1/tasks/" + url.PathEscape(id)
	}
	if kind == "music" {
		return "/v1/audio/music/tasks/" + url.PathEscape(id)
	}
	return "/v1/" + kind + "s/" + url.PathEscape(id)
}

func contentPath(kind, id string, index int) string {
	if kind == "video" && index == 1 {
		return "/v1/tasks/" + url.PathEscape(id) + "/artifacts/last_frame/content"
	}
	if kind == "audio_task" {
		return statusPath(kind, id) + "/artifacts/audio/content"
	}
	path := statusPath(kind, id) + "/content"
	if kind == "image" {
		return path + "?index=" + strconv.Itoa(index)
	}
	return path
}

func taskIdentity(body []byte) (string, string, bool, bool) {
	id, state, reconcile, code := parseTaskIdentity(body)
	return id, state, reconcile, code == ""
}

func parseTaskIdentity(body []byte) (string, string, bool, string) {
	var response map[string]any
	if json.Unmarshal(body, &response) != nil || response == nil {
		return "", "", false, "task_response_unreadable"
	}
	identity := response["task_id"]
	if identity == nil || identity == "" {
		identity = response["id"]
	}
	if identity == nil || identity == "" {
		return "", "", false, "task_id_missing"
	}
	id, isString := identity.(string)
	state, _ := response["status"].(string)
	if !isString || !validTaskID(id) {
		return "", "", false, "task_id_invalid"
	}
	reconciliationRequired, _ := response["reconciliation_required"].(bool)
	return id, strings.ToLower(state), reconciliationRequired, ""
}

func taskIdentityFailure(phase, code string, status int) receipt {
	message := "The task response could not be read as a complete JSON object."
	switch code {
	case "task_id_missing":
		message = "The response contains no non-empty top-level task_id or id."
	case "task_id_invalid":
		message = "A task ID field was returned, but its type or format is not supported by this executor."
	case "task_platform_mismatch":
		message = "The response did not confirm the expected task family. Keep the original task; do not resubmit."
	}
	return receipt{FailurePhase: phase, HTTPStatus: status, LocalErrorCode: code,
		ErrorMessage: message,
		NextAction:   "Use the existing safe support summary, including executor_version, for diagnosis. Do not infer that generation failed or that no charge occurred. Check the current host's installed version when explicitly requested; do not update, change transport or resubmit automatically."}
}

func terminalSuccess(state string) bool {
	return state == "completed" || state == "succeeded" || state == "success"
}

func terminalFailure(state string) bool {
	return state == "failed" || state == "cancelled" || state == "canceled" || state == "expired" || state == "error"
}

func (svc service) request(ctx context.Context, method, path string, body io.Reader, contentType string) ([]byte, int, int, string, string, error) {
	return svc.requestWithAuthentication(ctx, method, path, body, contentType, true)
}

func (svc service) requestWithAuthentication(ctx context.Context, method, path string, body io.Reader, contentType string, authenticated bool) ([]byte, int, int, string, string, error) {
	bearer := ""
	if authenticated {
		bearer = svc.token
	}
	return svc.requestWithBearer(ctx, method, path, body, contentType, bearer)
}

// Keep the configured credential available for response redaction even when a
// specific endpoint needs a normalized bearer or sends no authentication.
func (svc service) requestWithBearer(ctx context.Context, method, path string, body io.Reader, contentType, bearer string) ([]byte, int, int, string, string, error) {
	phase := "request"
	if path == "/v1/media/models" || path == "/v1/models" {
		phase = "catalog"
	}
	finishTiming := svc.timePhase(phase)
	defer finishTiming()
	req, err := http.NewRequestWithContext(ctx, method, svc.baseURL+path, body)
	if err != nil {
		return nil, 0, 0, "", "", err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method == http.MethodPost && (path == "/v1/images/edits" || path == "/v1/images/generations") && svc.submissionID != "" {
		req.Header.Set("X-Request-ID", svc.submissionID)
		req.Header.Set("X-PureTokens-Submission-ID", svc.submissionID)
	}
	svc.support.beginRequest(method, path)
	httpClient := fixedClient(svc.client)
	if isLargeMediaUpload(req, contentType) {
		httpClient = newLargeUploadClient(svc.client)
	}
	response, err := httpClient.Do(req)
	svc.support.observeResponse(response)
	if err != nil {
		if response == nil && svc.support != nil {
			svc.support.transportErrorCode = transportErrorCode(err)
		}
		return nil, 0, 0, "", "", err
	}
	defer response.Body.Close()
	bodyBytes, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if readErr != nil || len(bodyBytes) > maxResponseBytes {
		return nil, response.StatusCode, retryAfter(response), "", "", errAPIResponseUnreadable
	}
	if (strings.HasPrefix(path, imageSubmissionPath) || path == evaluationPath || path == "/v1/embeddings" || path == "/v1/rerank" || strings.HasSuffix(path, "/artifacts") || strings.Contains(path, "/download-link?")) && response.StatusCode >= 200 && response.StatusCode < 300 {
		// Validate before sanitization can collapse duplicate object keys.
		if _, err := strictEvaluationJSON(bodyBytes, maxResponseBytes); err != nil {
			return nil, response.StatusCode, retryAfter(response), "", "", errAPIResponseUnreadable
		}
	}
	if bearer != "" && bearer != svc.token {
		bodyBytes = sanitizeResponseJSON(bodyBytes, bearer)
	}
	bodyBytes = sanitizeResponseJSON(bodyBytes, svc.token)
	if bodyBytes == nil && response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil, response.StatusCode, retryAfter(response), "", "", errAPIResponseUnreadable
	}
	code, message := publicAPIError(bodyBytes)
	return bodyBytes, response.StatusCode, retryAfter(response), code, message, nil
}

func (svc service) download(ctx context.Context, path, kind, outputDir string) (string, int, int, string, string, error) {
	if !filepath.IsAbs(outputDir) {
		return "", 0, 0, "", "", errors.New("absolute output directory required")
	}
	outputID := fmt.Sprintf("puretokens-%x", sha256.Sum256([]byte(path)))
	for _, format := range []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/avif", "image/svg+xml", "video/mp4", "video/webm", "audio/mpeg", "audio/wav"} {
		candidate := filepath.Join(outputDir, outputID+"."+extensionFor(format, kind))
		if info, err := os.Lstat(candidate); err == nil {
			proof, known := svc.downloadProofs[candidate]
			if known && kind == "image" && (!imageFormatMatches(svc.imageFormat, proof.MediaType) || (proof.MediaType == "image/svg+xml" && !svc.allowSVG) || (svc.tailFrame && !contains([]string{"image/png", "image/jpeg", "image/webp"}, proof.MediaType))) {
				return "", 0, 0, "", "", errMediaFormatMismatch
			}
			if info.Mode().IsRegular() && known && proof.MediaType == format &&
				(!isTaskAudio(kind) || svc.musicFormat == "" || format == audioMIME(svc.musicFormat)) &&
				validDownloadProof(proof, kind) && svc.checkDownloadProof(candidate, proof) {
				return candidate, 200, 0, "", "", nil
			}
			return "", 0, 0, "", "", errors.New("existing output has no matching download proof; preserve it and choose another output directory")
		}
	}

	if svc.tailFrame {
		status, retry, code, message, err := svc.verifyTailFrame(ctx, svc.tailFrameTaskID)
		if err != nil {
			return "", status, retry, code, message, err
		}
	}
	finishResponse := svc.timePhase("content_response")
	defer finishResponse()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, svc.baseURL+path, nil)
	if err != nil {
		return "", 0, 0, "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+svc.token)
	client := fixedClient(svc.client)
	client.Timeout = svc.contentTimeout()
	svc.support.beginRequest(http.MethodGet, path)
	stopResponse := contentDeadline(cancel, svc.contentResponseBudget(), errContentResponseTimeout)
	response, err := client.Do(req)
	stopResponse()
	finishResponse()
	svc.support.observeResponse(response)
	if response != nil {
		defer response.Body.Close()
	}
	if cause := context.Cause(ctx); cause != nil {
		err = cause
	}
	if err != nil {
		return "", 0, 0, "", "", err
	}
	finishTiming := svc.timePhase("download")
	defer finishTiming()
	transfer := newContentTransfer(response)
	if svc.support != nil {
		svc.support.contentTransfer = transfer
	}
	reader := bufio.NewReader(&contentProgressReader{reader: response.Body, ctx: ctx, cancel: cancel,
		budget: svc.contentIdleBudget(), remaining: svc.contentIdleBudget(), transfer: transfer})
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(reader, maxResponseBytes))
		code, message := publicAPIError(sanitizeResponseJSON(body, svc.token))
		return "", response.StatusCode, retryAfter(response), code, message, errors.New("content request rejected")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if kind == "image" && !imageFormatMatches(svc.imageFormat, contentType) {
		return "", response.StatusCode, retryAfter(response), "", "", errMediaFormatMismatch
	}
	if (kind == "image" && !strings.HasPrefix(contentType, "image/")) || (kind == "video" && !strings.HasPrefix(contentType, "video/")) || (isTaskAudio(kind) && contentType != "audio/mpeg" && contentType != "audio/wav") || (contentType == "image/svg+xml" && (!svc.allowSVG || kind != "image" || response.StatusCode != http.StatusOK || response.Header.Get("Content-Range") != "")) || (svc.tailFrame && !contains([]string{"image/png", "image/jpeg", "image/webp"}, contentType)) {
		return "", response.StatusCode, retryAfter(response), "", "", errInvalidMedia
	}
	if isTaskAudio(kind) && svc.musicFormat != "" && contentType != audioMIME(svc.musicFormat) {
		return "", response.StatusCode, retryAfter(response), "", "", errInvalidMedia
	}
	limit := maxImageBytes
	if contentType == "image/svg+xml" {
		limit = maxSVGBytes
	} else if kind == "video" {
		limit = maxVideoBytes
	} else if isTaskAudio(kind) {
		limit = maxMusicBytes
	}
	if response.ContentLength > limit {
		return "", response.StatusCode, retryAfter(response), "", "", errMediaTooLarge
	}
	directory := outputDir
	if directory == "" {
		return "", response.StatusCode, 0, "", "", errors.New("explicit output directory required")
	}
	prefix, prefixErr := reader.Peek(512)
	if prefixErr != nil && !errors.Is(prefixErr, io.EOF) {
		return "", response.StatusCode, retryAfter(response), "", "", prefixErr
	}
	if contentType != "image/svg+xml" && !validMediaPrefix(prefix, contentType) {
		return "", response.StatusCode, 0, "", "", errInvalidMedia
	}
	extension := extensionFor(contentType, kind)
	file, err := os.CreateTemp(directory, ".puretokens-part-*."+extension)
	if err != nil {
		return "", response.StatusCode, retryAfter(response), "", "", err
	}
	name := file.Name()
	defer os.Remove(name)
	writer := io.LimitReader(reader, limit+1)
	streamDigest := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, streamDigest), writer)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		return "", response.StatusCode, retryAfter(response), "", "", errors.Join(copyErr, closeErr)
	}
	if written > limit {
		return "", response.StatusCode, retryAfter(response), "", "", errMediaTooLarge
	}
	if written == 0 || !timedMediaFile(svc, name, contentType) {
		return "", response.StatusCode, retryAfter(response), "", "", errInvalidMedia
	}
	// Hash the bytes as they are downloaded, avoiding an extra complete scan
	// of the temporary file. The finalized file is still re-read and verified.
	proof := downloadProof{SHA256: fmt.Sprintf("%x", streamDigest.Sum(nil)), Bytes: written, MediaType: contentType}
	destination := filepath.Join(directory, outputID+"."+extension)
	if err := os.Link(name, destination); err != nil {
		if os.IsExist(err) || copyDownloadExclusive(name, destination) != nil {
			return "", response.StatusCode, 0, "", "", errors.New("cannot finalize media file without overwriting existing output")
		}
	}
	if !svc.checkDownloadProof(destination, proof) {
		return "", response.StatusCode, 0, "", "", errors.New("download changed during finalization")
	}
	transfer.FileVerified = true
	if svc.downloadProofs != nil {
		svc.downloadProofs[destination] = proof
	}
	return destination, response.StatusCode, retryAfter(response), "", "", nil
}

func extensionFor(contentType, kind string) string {
	switch contentType {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "image/avif":
		return "avif"
	case "image/svg+xml":
		return "svg"
	case "video/mp4":
		return "mp4"
	case "video/webm":
		return "webm"
	case "audio/mpeg":
		return "mp3"
	case "audio/wav":
		return "wav"
	default:
		return map[string]string{"image": "img", "video": "video"}[kind]
	}
}

func retryAfter(response *http.Response) int {
	value, err := strconv.Atoi(strings.TrimSpace(response.Header.Get("Retry-After")))
	if err != nil {
		if at, parseErr := http.ParseTime(response.Header.Get("Retry-After")); parseErr == nil {
			value = int(time.Until(at).Seconds()) + 1
		}
	}
	if value <= 0 {
		return 0
	}
	return value
}

func publicAPIError(body []byte) (string, string) {
	var document map[string]any
	if json.Unmarshal(body, &document) != nil {
		return "", ""
	}
	if errorValue, ok := document["error"].(map[string]any); ok {
		code, _ := errorValue["code"].(string)
		message, _ := errorValue["message"].(string)
		return publicErrorCategory(code, message)
	}
	code, _ := document["code"].(string)
	message, _ := document["message"].(string)
	return publicErrorCategory(code, message)
}

var publicCodePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)
var credentialPattern = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]+|bearer\s+\S+|(?:api[_ -]?key|token|secret)\s*[:=]\s*\S+)`)

func safePublicString(value string) string {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if len(value) > 500 || strings.Contains(lower, "http:") || strings.Contains(lower, "https:") || credentialPattern.MatchString(value) || strings.Contains(lower, "stack trace") {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ""
		}
	}
	// Raw hostnames and paths do not belong in public API error messages.
	if regexp.MustCompile(`(?i)\b[a-z0-9-]+\.(com|net|org|internal|local|ai)\b`).MatchString(value) {
		return ""
	}
	return value
}

func apiFailure(phase string, status, retryAfterSecs int, code, message, next string) receipt {
	result := receipt{OK: false, FailurePhase: phase, HTTPStatus: status, APIErrorCode: code, ErrorMessage: message, NextAction: next, RetryAfterSecs: retryAfterSecs}
	if result.ErrorMessage == "" {
		result.ErrorMessage = "The Pure Tokens API request did not complete."
	}
	return result
}

func validationFailure(message string) receipt {
	return receipt{OK: false, FailurePhase: "validation", ErrorMessage: message, NextAction: "Correct the local request before trying again."}
}

func writeReceipt(output io.Writer, result receipt) {
	result = guideReceipt(result)
	if writer, ok := output.(*recordReceiptWriter); ok {
		writer.writeReceipt(result)
		return
	}
	result.NextRequest = nextSameTaskRequest(result)
	writeJSON(output, result)
}

func writeJSON(output io.Writer, value any) {
	if writer, ok := output.(*supportReceiptWriter); ok {
		writer.writeJSON(value)
		return
	}
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(value)
}

func clearString(value *string) {
	// Go strings cannot be reliably zeroed. Dropping the reference immediately
	// after a request still prevents any intentional persistence or logging.
	*value = ""
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
