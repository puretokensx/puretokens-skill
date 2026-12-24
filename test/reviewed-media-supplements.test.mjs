import assert from "node:assert/strict";
import test from "node:test";
import { supplementReviewedParameters } from "../scripts/reviewed-media-supplements.mjs";

test("Flash receives frame operations only when its own schema declares both frame fields", () => {
  const model = { id: "seedance-2.5-flash", parameterSchema: { properties: {
    first_frame_image: { type: "string" }, last_frame_image: { type: "string" },
    resolution: { type: "string", enum: ["480p", "720p"], default: "720p" }
  } } };
  const result = supplementReviewedParameters(model);
  assert.deepEqual(result.operations?.first_last_frame_video.requiredBodyFields,
    ["model", "prompt", "first_frame_image", "last_frame_image"]);
  assert.deepEqual(result.properties.resolution, model.parameterSchema.properties.resolution);
  assert.equal(result.properties.generate_audio, undefined);
  delete model.parameterSchema.properties.last_frame_image;
  assert.equal(supplementReviewedParameters(model).operations, undefined);
});

test("reviewed frame supplements preserve live authority and do not restore absent fields", () => {
  const model = { id: "seedance-2.0", parameterSchema: {
    properties: { first_frame_image: { type: "string" }, last_frame_image: { type: "string" } }
  } };
  const result = supplementReviewedParameters(model);
  assert.equal(Object.keys(result.operations).length, 3);
  assert.deepEqual(result.operations.first_last_frame_video.requiredBodyFields, ["model", "prompt", "first_frame_image", "last_frame_image"]);
  assert.equal(model.parameterSchema.operations, undefined);
  const live = structuredClone(model);
  live.parameterSchema.operations = { first_frame_video: { disabled: true } };
  assert.deepEqual(supplementReviewedParameters(live).operations.first_frame_video, { disabled: true });
  delete live.parameterSchema.properties.last_frame_image;
  assert.deepEqual(supplementReviewedParameters(live), live.parameterSchema);
  assert.equal(supplementReviewedParameters({ ...model, id: "unknown" }).operations, undefined);
  assert.equal(supplementReviewedParameters({ id: model.id }), undefined);
});

test("reviewed Grok edit boundaries narrow stale declarations without opening generation options", () => {
  const schema = {
    properties: { aspect_ratio: { type: "string", enum: ["16:9"] } },
    operations: { video_edit: { request: { path: "/v1/videos/edits" } }, image_to_video: { declared: true } }
  };
  for (const id of ["grok-imagine-video-1.5", "grok-imagine-video-1.5-preview"]) {
    const result = supplementReviewedParameters({ id, parameterSchema: schema });
    assert.equal(result.operations.video_edit, undefined);
    assert.equal(result.constraints.unsupported_operations.video_edit, true);
    assert.deepEqual(result.operations.image_to_video, schema.operations.image_to_video);
    assert.deepEqual(result.properties, schema.properties);
  }
  const standard = supplementReviewedParameters({ id: "grok-imagine-video", parameterSchema: schema });
  assert.deepEqual(standard.constraints.unsupported_parameters_by_operation.video_edit,
    ["duration", "seconds", "aspect_ratio", "aspectRatio", "resolution"]);
  assert.deepEqual(standard.properties.aspect_ratio.enum, ["16:9"]);
  assert.ok(schema.operations.video_edit, "source capture must not be mutated");
  assert.deepEqual(supplementReviewedParameters({ id: "grok-imagine-video-other", parameterSchema: schema }), schema);
});

test("Muse and Grok combine only same-route optional HTTPS inputs and preserve narrower limits", () => {
  const request = { method: "POST", path: "/v1/videos", contentType: "application/json" };
  const input = { field: "reference_images", required: false, maxItems: 10, transports: ["https_url"] };
  const schema = {
    operations: {
      video_generation: { request, inputs: { reference_images: input } },
      image_to_video: { request, inputs: {} },
      last_frame_video: { request, inputs: { reference_images: { ...input, maxItems: 3 } } }
    },
    constraints: { reference_counts: { max_total: 10 }, resolution_by_mode: { reference: ["480p"] } }
  };
  for (const id of ["muse-video-2.0", "grok-imagine-video-1.5"]) {
    const result = supplementReviewedParameters({ id, parameterSchema: schema });
    assert.deepEqual(result.operations.image_to_video.inputs.reference_images, input);
    assert.equal(result.operations.last_frame_video.inputs.reference_images.maxItems, 3);
    assert.equal(result.constraints.reference_counts.max_total, 10);
    assert.deepEqual(result.constraints.resolution_by_mode.reference, ["480p"]);
    assert.deepEqual(schema.operations.image_to_video.inputs, {});
    const other = structuredClone(schema);
    other.operations.video_generation.request = { ...request, path: "/v1/videos/edits" };
    assert.deepEqual(supplementReviewedParameters({ id, parameterSchema: other }).operations.image_to_video.inputs, {});
  }
});
