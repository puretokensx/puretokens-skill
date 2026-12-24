# Offline session JSON compaction

A host integration may supply an authorized, credential-free JSON snapshot before sending a request. The host must control the request body and check the receipt before using the output. The Skill cannot intercept traffic, read hidden chat history, shrink an in-flight request or make a rejected request safe to replay. Ordinary media work needs no snapshot.

```text
puretokens-api session-compress --request /absolute/path/session.json --output /absolute/path/session.compact.json
```

- Input is one UTF-8 JSON value from a regular file or stdin, up to 256 MiB. Use a private host-managed directory and a fresh output path. Never include connection settings or credentials. Recognized sensitive keys stop the operation. This check cannot identify arbitrary secrets in free text.
- At or below 50 MiB the output is byte-identical. Above it, only insignificant JSON whitespace is removed. Strings, image bytes, number spelling, keys, order and complete tool exchanges survive. A successful receipt reports sizes and `compression_applied`. The mode for changed snapshots is `json_whitespace`.
- A result still above the threshold returns `session_payload_still_too_large` without a replacement. Compact JSON containing Base64 often cannot shrink. The threshold is local and does not establish any provider limit.
- Output is published without overwriting an existing file. The original is always retained, including when an older integration passes `--delete-request` to this command. The host manages its own temporary files. Never log a snapshot or feed it into chat.
- The helper makes no network requests. A failure or HTTP 413 never authorizes automatic resubmission, degraded media or an invented history summary.
