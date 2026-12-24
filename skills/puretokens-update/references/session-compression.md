# Session Payload Compression

`puretokens-api session-compress` is a local, offline helper for hosts that can export and replace a conversation snapshot. It does not read credentials, open a network connection, submit media, or modify the host's stored conversation by itself.

## Automatic boundary

- The default threshold is **50 MiB** (`50 * 1024 * 1024` bytes).
- A snapshot at or below the threshold is copied byte-for-byte.
- A snapshot above the threshold is semantically compacted before the host sends it upstream.
- The compactor keeps the latest 32 message entries, message/task identifiers, roles, timestamps, current user decisions, and local asset paths when present.
- Older messages are replaced by bounded metadata with a byte count and SHA-256. Repeated binary data, Base64/data URLs, screenshots, and large tool outputs become local asset or text references. Credentials, authorization headers, cookies, API keys, secrets, passwords, and Base URLs are removed.
- The output is written atomically with mode `0600`. The original snapshot is never overwritten.
- If the compact snapshot still exceeds the threshold, the command stops before any upstream request and returns `session_payload_still_too_large`. It never retries a paid task or assumes that a 413 means no billing.

Example from a host integration:

```text
puretokens-api session-compress \
  --request /absolute/path/session.json \
  --output /absolute/path/session.compact.json \
  --delete-request
```

The command returns a small JSON report containing input/output bytes, whether compaction was applied, omitted message count, reference counts, and the output path. It never includes prompts, image bytes, credentials, or raw upstream responses.

## Host capability boundary

A Skill can optimize a host-provided snapshot and provide the compact file. It cannot rewrite a complete chat history that the host does not expose, and it cannot force a gateway to use a replacement file. Hosts must call this helper immediately before constructing the upstream request and use the returned compact snapshot for that request. Without a snapshot export and replacement hook, the Skill continues to reduce its own media inputs and tool receipts, but reports that whole-session compression is unavailable rather than claiming success.
