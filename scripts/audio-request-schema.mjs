// Development-only projection of the same reviewed profiles embedded in Go.
export function buildAudioRequestSchema(catalog) {
  const absolute = { type: "string", pattern: "^(?:/|[A-Za-z]:[\\\\/]|\\\\\\\\)[^\\u0000]+$(?![\\s\\S])" };
  const text = maxLength => ({ type: "string", minLength: 1, maxLength, pattern: "\\S" });
  return {
    $schema: "https://json-schema.org/draft/2020-12/schema",
    $id: "https://puretokensx.com/schemas/audio-request.schema.json",
    title: "One synchronous reviewed audio request",
    oneOf: Object.values(catalog.models).filter(p => p.operation !== "music" && p.executor_kind !== "audio_task").map(p => {
      const properties = { operation: { const: p.operation }, model: { const: p.model } };
      const required = ["operation", "model"];
      const add = (key, rule, mandatory = true) => {
        properties[key] = rule;
        if (mandatory) required.push(key);
      };
      if (p.operation !== "transcribe") {
        add("response_format", { enum: p.formats });
        add("output_dir", absolute);
      }
      if (["speech", "voice_change"].includes(p.operation)) {
        add("voice", p.voice_pattern
          ? { type: "string", maxLength: 120, pattern: p.voice_pattern + "(?![\\s\\S])" }
          : { enum: Object.keys(p.voices) });
      }
      if (p.operation === "speech") {
        add("input", text(p.max_input_characters));
        if (p.speed_min) add("speed", { type: "number", minimum: p.speed_min, maximum: p.speed_max }, false);
        if (p.volume_min) add("volume", { type: "number", minimum: p.volume_min, maximum: p.volume_max }, false);
        if (p.supports_instruction) add("instruction", text(500), false);
      }
      let anyOf;
      if (["generate", "music_sync"].includes(p.operation)) {
        if (p.supports_scripts) {
          add("instruction", text(p.max_instruction_characters), false);
          add("scripts", {
            type: "array",
            minItems: 1,
            items: {
              type: "object",
              required: ["text"],
              properties: {
                speaker: text(p.max_roles_characters || 500),
                text: text(p.max_scripts_characters)
              },
              additionalProperties: false
            }
          }, false);
          anyOf = [{ required: ["instruction"] }, { required: ["scripts"] }];
        } else {
          add("instruction", text(p.max_instruction_characters));
        }
        if (p.supports_roles) {
          add("roles", {
            type: "array",
            minItems: 1,
            items: {
              type: "object",
              required: ["name", "description"],
              properties: {
                name: text(p.max_roles_characters),
                description: text(p.max_roles_characters)
              },
              additionalProperties: false
            }
          }, false);
        }
        if (p.speed_min) add("speed", { type: "number", minimum: p.speed_min, maximum: p.speed_max }, false);
        if (p.volume_min) add("volume", { type: "number", minimum: p.volume_min, maximum: p.volume_max }, false);
        if (p.sample_rates) add("sample_rate", { type: "integer", enum: p.sample_rates }, false);
        if (p.text_normalizations) add("text_normalization", { enum: p.text_normalizations }, false);
        if (p.supports_pronunciation_map) add("pronunciation_map", { type: "object" }, false);
        if (p.duration_max) add("duration_seconds", {
          type: "number", minimum: p.duration_min, maximum: p.duration_max,
          ...(p.duration_milliseconds ? { multipleOf: 0.001 } : {})
        });
        if (p.instrumental_required) add("instrumental", { type: "boolean" });
      }
      if (["transcribe", "voice_change"].includes(p.operation)) add("file", absolute);
      if (p.operation === "transcribe") {
        if (p.transcript_formats) add("response_format", { enum: p.transcript_formats }, false);
        if (p.supports_hotwords) add("hotwords", { type: "array", items: { type: "string", minLength: 1, pattern: "\\S" } }, false);
      }
      return { type: "object", required, properties, ...(anyOf ? { anyOf } : {}), additionalProperties: false };
    })
  };
}
