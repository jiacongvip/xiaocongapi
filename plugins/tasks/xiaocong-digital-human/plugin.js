export const meta = {
  apiVersion: 1,
  key: "xiaocong-digital-human",
  name: "Xiaocong Digital Human",
  icon: "text:小葱",
  description: {
    en: "Xiaocong digital human video, speech synthesis, image generation, and avatar or voice cloning",
    zh: "小葱数字人视频、语音合成、图片生成、形象与声音克隆",
  },
  version: "0.3.0",
  author: { name: "Xiaocong" },
  models: [
    "xdh-avatar-video",
    "xdh-audio",
    "xdh-image",
    "xdh-avatar-clone",
    "xdh-voice-clone",
    "gpt-image-2",
    "gpt-image-2.5-flare",
    "gpt-image-2.5-sunburst",
  ],
  fetchMode: "per_task",
  // Type-61 Task Plugin channels copy this default when their Base URL is empty.
  baseUrl: "http://host.docker.internal",
  protocols: [{ name: "openai_image", models: ["gpt-image-2", "gpt-image-2.5-flare", "gpt-image-2.5-sunburst"] }],
  usageSchema: {},
  usageProfiles: [
    {
      models: ["xdh-avatar-video"],
      schema: {
        seconds: {
          type: "number",
          unit: "second",
          description: { en: "Digital human video generation unit price", zh: "数字人视频生成单价" },
        },
      },
    },
    {
      models: ["xdh-audio"],
      schema: {
        characters: {
          type: "number",
          unit: "credit",
          description: { en: "Speech synthesis unit price", zh: "语音合成单价" },
        },
      },
    },
    {
      models: ["xdh-image", "gpt-image-2", "gpt-image-2.5-flare", "gpt-image-2.5-sunburst"],
      schema: {
        image_count: {
          type: "number",
          unit: "count",
          unitLabel: { en: "image", zh: "张" },
          description: { en: "Image generation unit price", zh: "图片生成单价" },
        },
      },
    },
    {
      models: ["xdh-avatar-clone", "xdh-voice-clone"],
      schema: {
        count: {
          type: "number",
          unit: "count",
          unitLabel: { en: "clone", zh: "个" },
          description: { en: "Clone unit price", zh: "克隆单价" },
        },
      },
    },
  ],
};

const TASK_TYPES = {
  "xdh-avatar-video": "avatar_video",
  "xdh-audio": "audio",
  "xdh-image": "image",
  "xdh-avatar-clone": "avatar_clone",
  "xdh-voice-clone": "voice_clone",
  "gpt-image-2": "image",
  "gpt-image-2.5-flare": "image",
  "gpt-image-2.5-sunburst": "image",
};

const DUOMI_IMAGE_MODELS = ["gpt-image-2", "gpt-image-2.5-flare", "gpt-image-2.5-sunburst"];

const MAX_SECONDS = 3600;
const MAX_CHARACTERS = 200000;

function trimmed(value) {
  return String(value || "").trim();
}

function textOf(req) {
  return trimmed(req.text ?? req.content ?? req.prompt ?? req.script);
}

function isDuomiImageModel(model) {
  return DUOMI_IMAGE_MODELS.indexOf(trimmed(model)) >= 0;
}

function pluginBaseURL(ctx) {
  const base = trimmed(ctx.baseUrl).replace(/\/+$/, "");
  if (!base) throw new Error("channel base URL is required");
  return base;
}

function duomiHeaders(ctx) {
  const key = trimmed(ctx.apiKey);
  if (!key || key.indexOf("|") >= 0) throw new Error("invalid 多米 channel key");
  return {
    Authorization: "Bearer " + key,
    "Content-Type": "application/json",
    Accept: "application/json",
  };
}

function duomiImagePayload(req, model) {
  const prompt = trimmed(req.prompt ?? req.text ?? req.content);
  if (!prompt) throw new Error("prompt is required");
  const payload = {
    model: trimmed(model) || "gpt-image-2.5-flare",
    prompt: prompt.length > 5000 ? prompt.slice(0, 5000) : prompt,
    size: trimmed(req.size) || "1024x1024",
    quality: trimmed(req.quality) || "high",
  };
  const images = [];
  const raw = req.image !== undefined ? req.image : req.images;
  const list = Array.isArray(raw) ? raw : raw ? [raw] : [];
  for (let i = 0; i < list.length; i++) {
    const item = list[i];
    const url = trimmed(typeof item === "string" ? item : item && item.url);
    if (/^https?:\/\//i.test(url)) images.push(url);
  }
  if (images.length === 1) payload.image = images[0];
  else if (images.length > 1) payload.image = images;
  return payload;
}

function duomiRemoteId(body) {
  const root = body && typeof body === "object" ? body : {};
  const nested = root.data && typeof root.data === "object" && !Array.isArray(root.data) ? root.data : {};
  return trimmed(root.id || root.task_id || nested.id || nested.task_id);
}

function duomiImageURL(body) {
  const root = body && typeof body === "object" ? body : {};
  const data = root.data && typeof root.data === "object" && !Array.isArray(root.data) ? root.data : root;
  const images = data.images || data.data;
  if (Array.isArray(images)) {
    for (let i = 0; i < images.length; i++) {
      const item = images[i];
      const url = trimmed(typeof item === "string" ? item : item && (item.url || item.image_url));
      if (url) return url;
    }
  }
  return trimmed(root.url || data.url || data.image_url || root.image_url);
}

function duomiState(body) {
  const root = body && typeof body === "object" ? body : {};
  return trimmed(root.state || root.status).toLowerCase();
}

function duomiErrorMessage(body, fallback) {
  const root = body && typeof body === "object" ? body : {};
  const data = root.data && typeof root.data === "object" && !Array.isArray(root.data) ? root.data : {};
  const error = root.error && typeof root.error === "object" ? root.error : {};
  return trimmed(data.description || root.message || root.msg || error.message || fallback || "生图失败");
}

function taskTypeOf(model) {
  const taskType = TASK_TYPES[trimmed(model)];
  if (!taskType) throw new Error("unsupported digital human model: " + trimmed(model));
  return taskType;
}

function taskTitle(taskType) {
  return {
    avatar_video: "数字人视频",
    audio: "语音合成",
    image: "图片生成",
    avatar_clone: "数字人克隆",
    voice_clone: "声音克隆",
  }[taskType] || "数字人任务";
}

// ---------------------------------------------------------------------------
// NiwaAI direct mode: niwaai|appId|secret
// ---------------------------------------------------------------------------

function directMode(ctx) {
  return trimmed(ctx.apiKey).startsWith("niwaai|");
}

function niwaaiCredentials(ctx) {
  const parts = trimmed(ctx.apiKey).split("|");
  if (parts.length !== 3 || parts[0] !== "niwaai" || !trimmed(parts[1]) || !trimmed(parts[2])) {
    throw new Error("invalid NiwaAI channel key: expected niwaai|appId|secret");
  }
  return { appId: trimmed(parts[1]), secret: trimmed(parts[2]) };
}

function niwaaiHeaders(ctx) {
  const { appId, secret } = niwaaiCredentials(ctx);
  const timestamp = utils.unixNow();
  const sign = utils.hmacSHA256("appId=" + appId + "&timestamp=" + timestamp, secret);
  return {
    appId: appId,
    timestamp: String(timestamp),
    sign: sign,
    "Content-Type": "application/json",
    Accept: "application/json",
  };
}

function niwaaiURL(ctx, path) {
  const base = trimmed(ctx.baseUrl).replace(/\/+$/, "");
  if (!base) throw new Error("channel base URL is required");
  return base + path;
}

function niwaaiSearchId(ctx) {
  const { appId } = niwaaiCredentials(ctx);
  return appId + "00000000" + utils.unixNow() + String(Math.floor(Math.random() * 10000));
}

function resolveNiwaaiVoiceId(id) {
  const key = trimmed(id);
  const aliases = {
    "热心老板": "44",
    warm_boss: "44",
    "避坑提醒": "60",
    warn_friend: "60",
    "稳重师傅": "51",
    steady_pro: "51",
    "带看效果": "79",
    show_result: "79",
  };
  if (aliases[key]) return aliases[key];
  return key || "44";
}

function isPublicNiwaaiVoice(id) {
  const n = Number(trimmed(id));
  return Number.isInteger(n) && n > 0 && n < 1000;
}

function niwaaiTTSPayload(req) {
  const voiceId = resolveNiwaaiVoiceId(req.selected_voice_id ?? req.voice_id ?? req.resolved_voice_id);
  const text = textOf(req);
  if (!text) throw new Error("text is required");
  const modelType = Number(req.model_type) === 1 || Number(req.model_type) === 2
    ? Number(req.model_type)
    : (isPublicNiwaaiVoice(voiceId) ? 1 : 2);
  return {
    voice_id: /^\d+$/.test(voiceId) ? Number(voiceId) : voiceId,
    model_type: modelType,
    text: text,
    content: text,
    format: "WAV_16000HZ_MONO_16BIT",
    volume: 60,
    speech_rate: 1,
    pitch_rate: 1,
    bit_rate: 32,
    enable_word_timestamp: false,
    seed: 0,
    language_hints: [trimmed(req.language) || "zh"],
    instruction: trimmed(req.instruction) || "请用有情绪的口语说话，像店里的人在跟客人聊，不要播音腔。",
    enable_aigc_tag: false,
    aigc_propagator: "",
    aigc_propagate_id: "",
    hot_fix: "",
    enable_markdown_filter: false,
  };
}

function niwaaiVideoRequest(ctx, req) {
  const { appId } = niwaaiCredentials(ctx);
  const audioUrl = trimmed(req.audio_url ?? req.audio_oss_url);
  if (!audioUrl) throw new Error("audio_url is required; synthesize speech first");
  const text = textOf(req);
  const platform = trimmed(req.avatar_platform_code ?? req.platform_code ?? req.model_code).toUpperCase();
  const imgUrl = trimmed(req.img_url ?? req.cover_url);
  const videoUrl = trimmed(req.video_url ?? req.sample_url);
  const modelId = trimmed(req.avatar_model_id ?? req.selected_avatar_model_id ?? req.model_id);
  const searchId = trimmed(req.channel_search_id) || niwaaiSearchId(ctx);
  if (platform.indexOf("XPRO") >= 0) {
    if (!/^https?:\/\//i.test(imgUrl)) throw new Error("XPro 照片数字人需要公网图片地址（img_url）");
    return {
      path: "/openapi/video/submitImageHuman",
      body: {
        platform_code: "XPro",
        prompt: text || "数字人口播",
        img_url: imgUrl,
        audio_url: audioUrl,
        model: trimmed(req.xpro_model) || "XPro1.0",
        channel_search_id: searchId,
      },
    };
  }
  if (platform.indexOf("MAX") >= 0) {
    const body = {
      platform_code: "Max",
      model: trimmed(req.max_avatar_model) || "Max1.0",
      audio_url: audioUrl,
      channel_search_id: searchId,
    };
    if (/^https?:\/\//i.test(videoUrl) && !isImageSample(videoUrl)) {
      body.video_url = videoUrl;
      body.model_id = null;
      body.model_type = null;
    } else if (modelId && /^\d+$/.test(modelId)) {
      body.model_id = Number(modelId);
      body.model_type = 2;
    } else {
      throw new Error("Max 视频数字人需要公网视频地址（video_url）或已克隆的 model_id");
    }
    return { path: "/openapi/video/submitVideo", body: body };
  }
  if (!modelId) throw new Error("VPro/Pro 视频数字人需要先克隆视频形象（缺少 model_id）");
  return {
    path: "/openapi/video/merge",
    body: {
      voice_type: 2,
      model_id: modelId,
      audio_oss_url: audioUrl,
      model_type: 2,
      channel_search_id: searchId,
    },
  };
}

function cloneSampleUrl(req) {
  return trimmed(req.sample_url ?? req.url ?? req.audio_url ?? req.video_url ?? req.cover_url);
}

function isImageSample(url) {
  return /\.(png|jpe?g|webp|gif|bmp|avif)([?#]|$)/i.test(url);
}

function isVideoSample(url) {
  return /\.(mp4|mov|webm|mkv|m4v)([?#]|$)/i.test(url);
}

function isAudioSample(url) {
  return /\.(mp3|wav|m4a|aac|ogg|flac)([?#]|$)/i.test(url);
}

function clonePreviewFields(req) {
  const sampleUrl = cloneSampleUrl(req);
  const fields = {};
  if (sampleUrl) fields.sample_url = sampleUrl;
  if (isImageSample(sampleUrl)) fields.cover_url = sampleUrl;
  if (isVideoSample(sampleUrl)) fields.video_url = sampleUrl;
  if (isAudioSample(sampleUrl)) fields.audio_url = sampleUrl;
  const coverUrl = trimmed(req.cover_url ?? req.preview_url);
  if (coverUrl && isImageSample(coverUrl)) fields.cover_url = coverUrl;
  return fields;
}

function niwaaiCloneRequest(ctx, req, taskType) {
  const sampleUrl = cloneSampleUrl(req);
  if (!sampleUrl) throw new Error("sample_url is required; upload the material first");
  const name = trimmed(req.name ?? req.title) || (taskType === "voice_clone" ? "我的声音" : "我的数字人");
  const sex = Number(req.sex) === 2 ? 2 : 1;
  const modelCode = trimmed(req.model_code ?? req.avatar_platform_code ?? req.platform_code).toUpperCase();

  if (taskType === "voice_clone") {
    if (modelCode === "MAX") {
      return {
        path: "/openapi/figure/maxVoiceClone",
        body: {
          voice_service_code: "Max",
          voice_url: sampleUrl,
          sex: sex,
          voice_name: name,
          prompt_audio_url: sampleUrl,
          text: textOf(req) || "您好，很高兴为您提供配音服务。",
          model: trimmed(req.minimax_model) || "speech-2.8-hd",
        },
      };
    }
    if (modelCode === "NWMAX") {
      const promptText = textOf(req) || "您好，很高兴为您提供配音服务。";
      return {
        path: "/openapi/figure/NWMaxClone",
        body: {
          voice_service_code: "NWMax",
          voice_name: name,
          sex: sex,
          model: trimmed(req.minimax_model),
          input: {
            audio_url: sampleUrl,
            clone_prompt: { prompt_audio: sampleUrl, prompt_text: promptText },
            text: promptText,
            need_noise_reduction: 0,
            need_volume_normalization: 0,
            aigc_watermark: 0,
          },
        },
      };
    }
    if (modelCode === "PRO") {
      return {
        path: "/openapi/figure/voiceClone",
        body: {
          voice_service_code: "Pro",
          voice_name: name,
          voice_url: sampleUrl,
          description: trimmed(req.description ?? req.instruction) || name,
          sex: sex,
        },
      };
    }
    return {
      path: "/openapi/figure/proVoiceClone",
      body: {
        voice_service_code: "SPro",
        url: sampleUrl,
        sex: sex,
        prefix: name,
        target_model: "cosyvoice-v3.5-flash",
        language_hints: [trimmed(req.language) || "zh"],
        max_prompt_audio_length: 25,
        enable_preprocess: true,
      },
    };
  }

  if (modelCode === "XPRO") {
    throw new Error("XPro 为照片数字人（免克隆），请直接保存图片到本地形象库，合成时传 img_url");
  }
  if (modelCode === "MAX") {
    throw new Error("Max 为免克隆视频数字人，请直接保存视频到本地形象库，合成时传 video_url");
  }
  if (isImageSample(sampleUrl)) {
    throw new Error("VPro/Pro 视频数字人克隆只能上传视频，不能上传图片");
  }
  return {
    path: "/openapi/video/clone",
    body: {
      sex: sex,
      name: name,
      platform_code: modelCode || "VPro",
      video_oss_url: sampleUrl,
    },
  };
}

// ---------------------------------------------------------------------------
// Driver hooks
// ---------------------------------------------------------------------------

export function buildSubmitRequest(ctx) {
  const model = ctx.upstreamModel || ctx.model;
  if (isDuomiImageModel(model)) {
    const req = ctx.requestBody && typeof ctx.requestBody === "object" && !Array.isArray(ctx.requestBody) ? ctx.requestBody : {};
    return {
      url: pluginBaseURL(ctx) + "/v1/images/generations?async=true",
      method: "POST",
      headers: duomiHeaders(ctx),
      body: duomiImagePayload(req, model),
      action: "image",
    };
  }
  const taskType = taskTypeOf(model);
  if (directMode(ctx)) {
    const req = ctx.requestBody && typeof ctx.requestBody === "object" && !Array.isArray(ctx.requestBody) ? ctx.requestBody : {};
    if (taskType === "audio") {
      const body = niwaaiTTSPayload(req);
      const voiceModel = trimmed(req.voice_model_code ?? req.model_code).toUpperCase();
      const path = Number(body.model_type) === 1
        ? "/openapi/figure/audioMerge"
        : voiceModel === "SPRO"
          ? "/openapi/figure/proVoiceMerge"
          : "/openapi/figure/audioMerge";
      return {
        url: niwaaiURL(ctx, path),
        method: "POST",
        headers: niwaaiHeaders(ctx),
        body: body,
        action: taskType,
      };
    }
    if (taskType === "avatar_video") {
      const request = niwaaiVideoRequest(ctx, req);
      return {
        url: niwaaiURL(ctx, request.path),
        method: "POST",
        headers: niwaaiHeaders(ctx),
        body: request.body,
        action: taskType,
      };
    }
    if (taskType === "avatar_clone" || taskType === "voice_clone") {
      const request = niwaaiCloneRequest(ctx, req, taskType);
      return {
        url: niwaaiURL(ctx, request.path),
        method: "POST",
        headers: niwaaiHeaders(ctx),
        body: request.body,
        action: taskType,
      };
    }
    throw new Error("direct NiwaAI mode does not support " + taskType);
  }
  throw new Error("digital human task plugin requires a NiwaAI direct channel key")
}

export function parseSubmitResponse(ctx, resp) {
  const envelope = (resp && resp.body) || {};
  const model = ctx.upstreamModel || ctx.model;
  if (isDuomiImageModel(model)) {
    const err = duomiErrorMessage(envelope, "");
    const taskId = duomiRemoteId(envelope);
    if (!taskId) throw new Error(err || "多米未返回任务 ID");
    const req = ctx.requestBody && typeof ctx.requestBody === "object" ? ctx.requestBody : {};
    return {
      taskId: taskId,
      taskData: {
        task_type: "image",
        model: trimmed(model),
        prompt: trimmed(req.prompt || req.text),
      },
      state: { task_type: "image" },
    };
  }
  const taskType = taskTypeOf(model);
  if (directMode(ctx)) {
    if (Number(envelope.code) !== 1) throw new Error(trimmed(envelope.msg) || "NiwaAI submit failed");
    const data = envelope.data;
    if (taskType === "audio") {
      const text = textOf(ctx.requestBody || {});
      const state = { task_type: "audio", characters: text.length };
      const taskData = { task_type: "audio", billing_quantity: text.length, input: { text: text } };
      const audioUrl = data && typeof data === "object" ? trimmed(data.audio_url) : "";
      if (audioUrl) {
        taskData.audio_url = audioUrl;
        return { taskId: trimmed(data.audio_id) || "tts-" + utils.uuid(), taskData: taskData, state: state, immediate: { status: "SUCCESS", progress: "100%", url: audioUrl } };
      }
      const audioId = data && typeof data === "object" ? trimmed(data.audio_id || data.id) : trimmed(data);
      if (!audioId) throw new Error("NiwaAI TTS returned no audio id");
      return { taskId: audioId, taskData: taskData, state: state };
    }
    if (taskType === "voice_clone") {
      const voiceId = data && typeof data === "object"
        ? trimmed(data.voice_id || data.profile_id || data.id)
        : trimmed(data);
      if (!voiceId) throw new Error("NiwaAI voice clone returned no voice id");
      const req = ctx.requestBody && typeof ctx.requestBody === "object" ? ctx.requestBody : {};
      const name = trimmed(req.name) || "我的声音";
      const preview = clonePreviewFields(req);
      return {
        taskId: voiceId,
        taskData: Object.assign({ task_type: "voice_clone", voice_id: voiceId, name: name, model_code: trimmed(req.model_code) }, preview),
        state: { task_type: "voice_clone" },
        immediate: { status: "SUCCESS", progress: "100%", url: preview.sample_url || preview.audio_url || "" },
      };
    }
    if (taskType === "avatar_clone") {
      const modelId = data && typeof data === "object"
        ? trimmed(data.model_id || data.profile_id || data.id)
        : trimmed(data);
      if (!modelId) throw new Error("NiwaAI avatar clone returned no model id");
      const req = ctx.requestBody && typeof ctx.requestBody === "object" ? ctx.requestBody : {};
      const name = trimmed(req.name) || "我的数字人";
      const preview = clonePreviewFields(req);
      return {
        taskId: modelId,
        taskData: Object.assign({ task_type: "avatar_clone", model_id: modelId, name: name, model_code: trimmed(req.model_code) }, preview),
        state: { task_type: "avatar_clone" },
        immediate: { status: "SUCCESS", progress: "100%", url: preview.cover_url || preview.sample_url || preview.video_url || "" },
      };
    }
    const videoId = data && typeof data === "object" ? trimmed(data.video_id || data.id) : trimmed(data);
    if (!videoId) throw new Error("NiwaAI video returned no video id");
    const duration = Number(ctx.requestBody && ctx.requestBody.audio_duration) || 0;
    return {
      taskId: videoId,
      taskData: { task_type: "avatar_video", billing_quantity: duration, input: { audio_duration: duration, audio_url: trimmed(ctx.requestBody && ctx.requestBody.audio_url) } },
      state: { task_type: "avatar_video", audio_duration: duration },
    };
  }
  throw new Error("digital human task plugin requires a NiwaAI direct channel key")
}

export function buildQueryRequest(ctx) {
  const model = ctx.model || ctx.upstreamModel;
  const state = ctx.state && typeof ctx.state === "object" ? ctx.state : {};
  if (isDuomiImageModel(model) || (!directMode(ctx) && trimmed(state.task_type) === "image")) {
    return {
      url: pluginBaseURL(ctx) + "/v1/tasks/" + encodeURIComponent(ctx.taskId),
      method: "GET",
      headers: duomiHeaders(ctx),
    };
  }
  if (directMode(ctx)) {
    const state = ctx.state && typeof ctx.state === "object" ? ctx.state : {};
    const taskType = trimmed(state.task_type) || taskTypeOf(ctx.model || ctx.upstreamModel);
    const path = taskType === "audio"
      ? "/openapi/figure/audioMergeStatus/" + encodeURIComponent(ctx.taskId)
      : "/openapi/video/cloneStatus/" + encodeURIComponent(ctx.taskId);
    return { url: niwaaiURL(ctx, path), method: "GET", headers: niwaaiHeaders(ctx) };
  }
  throw new Error("digital human task plugin requires a NiwaAI direct channel key")
}

export function parseTaskResult(ctx, body) {
  const envelope = body && typeof body === "object" ? body : {};
  const model = ctx.model || ctx.upstreamModel;
  const ctxState = ctx.state && typeof ctx.state === "object" ? ctx.state : {};
  if (isDuomiImageModel(model) || (!directMode(ctx) && trimmed(ctxState.task_type) === "image")) {
    const state = duomiState(envelope);
    const progress = Number(envelope.progress);
    const progressText = Number.isFinite(progress) ? Math.max(1, Math.min(99, progress)) + "%" : "45%";
    if (state === "error" || state === "failed") {
      return {
        code: 0,
        status: "FAILURE",
        progress: "100%",
        reason: duomiErrorMessage(envelope, "生图失败"),
        state: { task_type: "image" },
      };
    }
    if (state === "succeeded" || state === "success") {
      const url = duomiImageURL(envelope);
      if (!url) {
        return { code: 0, status: "FAILURE", progress: "100%", reason: "多米未返回图片地址", state: { task_type: "image" } };
      }
      return { code: 0, status: "SUCCESS", progress: "100%", url: url, state: { task_type: "image" } };
    }
    return {
      code: 0,
      status: state === "pending" || state === "queued" ? "QUEUED" : "IN_PROGRESS",
      progress: progressText,
      state: { task_type: "image" },
    };
  }
  if (directMode(ctx)) {
    if (Number(envelope.code) !== 1) {
      return { status: "UNKNOWN", reason: trimmed(envelope.msg) || "NiwaAI query failed" };
    }
    const data = envelope.data && typeof envelope.data === "object" ? envelope.data : {};
    const state = ctx.state && typeof ctx.state === "object" ? ctx.state : {};
    const taskType = trimmed(state.task_type) || taskTypeOf(ctx.model || ctx.upstreamModel);
    const mergeStatus = Number(data.merge_status);
    if (taskType === "avatar_clone" || taskType === "voice_clone") {
      const id = taskType === "voice_clone"
        ? trimmed(data.voice_id || data.profile_id || data.id)
        : trimmed(data.model_id || data.profile_id || data.id);
      if (id && mergeStatus !== 3) {
        return { code: 0, status: "SUCCESS", progress: "100%", state: { task_type: taskType } };
      }
      if (mergeStatus === 3) {
        return { code: 0, status: "FAILURE", progress: "100%", reason: trimmed(data.fail_reason || data.err_msg) || "NiwaAI clone failed", state: { task_type: taskType } };
      }
      return { code: 0, status: mergeStatus === 0 ? "QUEUED" : "IN_PROGRESS", progress: mergeStatus === 0 ? "30%" : "70%", state: { task_type: taskType } };
    }
    if (taskType === "audio") {
      if (mergeStatus === 2 && trimmed(data.audio_url)) {
        return { code: 0, status: "SUCCESS", progress: "100%", url: trimmed(data.audio_url), state: { task_type: "audio", characters: Number(state.characters) || 0 } };
      }
      if (mergeStatus === 3) {
        return { code: 0, status: "FAILURE", progress: "100%", reason: trimmed(data.err_msg) || "NiwaAI TTS failed", state: { task_type: "audio" } };
      }
      return { code: 0, status: mergeStatus === 0 ? "QUEUED" : "IN_PROGRESS", progress: mergeStatus === 0 ? "30%" : "50%", state: { task_type: "audio", characters: Number(state.characters) || 0 } };
    }
    if (mergeStatus === 2 && trimmed(data.video_url)) {
      return { code: 0, status: "SUCCESS", progress: "100%", url: trimmed(data.video_url), state: { task_type: "avatar_video", audio_duration: Number(data.billing_duration) || Number(state.audio_duration) || 0 } };
    }
    if (mergeStatus === 3) {
      return { code: 0, status: "FAILURE", progress: "100%", reason: trimmed(data.fail_reason) || "NiwaAI video failed", state: { task_type: "avatar_video" } };
    }
    return { code: 0, status: mergeStatus === 0 ? "QUEUED" : "IN_PROGRESS", progress: mergeStatus === 0 ? "30%" : "50%", state: { task_type: "avatar_video", audio_duration: Number(state.audio_duration) || 0 } };
  }
  return { status: "UNKNOWN", reason: "digital human task plugin requires a NiwaAI direct channel key" };
}

function outputURL(task) {
  const row = task && typeof task === "object" ? task : {};
  return trimmed(row.cover_url || row.video_url || row.audio_url || row.download_url || row.image_url || row.sample_url || row.url);
}

function taskData(ctx) {
  const data = (ctx && ctx.data) || {};
  if (data.data && typeof data.data === "object" && !Array.isArray(data.data)) return data.data;
  return data;
}

function artifactKind(row, url) {
  const taskType = trimmed(row.task_type);
  if (taskType === "voice_clone" || trimmed(row.audio_url) || isAudioSample(url)) return { type: "audio", mimeType: "audio/mpeg" };
  if (taskType === "image") return { type: "image", mimeType: "image/png" };
  if (isImageSample(url) || (trimmed(row.cover_url) === url && url)) return { type: "image", mimeType: "image/jpeg" };
  if (taskType === "avatar_clone" || trimmed(row.video_url) || isVideoSample(url)) return { type: "video", mimeType: "video/mp4" };
  return { type: "image", mimeType: "image/png" };
}

export function listArtifacts(task) {
  if (!task || task.status !== "SUCCESS") return [];
  const row = taskData(task);
  const url = outputURL(row) || trimmed(task.url) || duomiImageURL(row);
  if (!url) return [];
  const kind = artifactKind(row, url);
  return [{ key: "output", type: kind.type, mimeType: kind.mimeType }];
}

export function buildContentRequest(ctx) {
  const row = taskData(ctx);
  const url = outputURL(row) || trimmed(ctx.url) || duomiImageURL(row);
  if (!url) throw new Error("artifact_not_found");
  return { url: url, method: "GET", credentialless: true };
}

function firstPositive() {
  for (let index = 0; index < arguments.length; index += 1) {
    const value = Number(arguments[index]);
    if (Number.isFinite(value) && value > 0) return value;
  }
  return 0;
}

function estimatedSeconds(req) {
  const explicit = firstPositive(req.audio_seconds, req.audio_duration, req.duration);
  if (explicit > 0) return Math.min(MAX_SECONDS, explicit);
  const text = textOf(req);
  return Math.max(1, Math.min(MAX_SECONDS, Math.ceil(text.length / 4)));
}

export function extractUsage(ctx) {
  if (ctx.usagePurpose === "billing_ratios") return null;
  const req = ctx.requestBody && typeof ctx.requestBody === "object" ? ctx.requestBody : {};
  const taskType = taskTypeOf(ctx.upstreamModel || ctx.model);
  if (taskType === "avatar_video") return { seconds: estimatedSeconds(req) };
  if (taskType === "audio") {
    const characters = textOf(req).length;
    if (characters <= 0) throw new Error("text is required");
    return { characters: Math.min(MAX_CHARACTERS, characters) };
  }
  if (taskType === "image") return { image_count: 1 };
  return { count: 1 };
}

export function extractUsageOnComplete(ctx, _result, body) {
  const task = body && typeof body === "object" ? (body.data && typeof body.data === "object" ? body.data : body) : {};
  const state = ctx && ctx.state && typeof ctx.state === "object" ? ctx.state : {};
  const taskType = trimmed(state.task_type) || trimmed(task.task_type);
  const input = task.input && typeof task.input === "object" ? task.input : {};
  if (taskType === "avatar_video") {
    const seconds = firstPositive(task.billing_duration, state.audio_duration, input.audio_seconds, input.audio_duration, task.billing_quantity);
    if (seconds > 0 && seconds <= MAX_SECONDS) return { seconds: seconds };
    return null;
  }
  if (taskType === "audio") {
    const characters = firstPositive(task.billing_quantity, state.characters, input.text ? String(input.text).length : 0);
    if (characters > 0 && characters <= MAX_CHARACTERS) return { characters: characters };
    return null;
  }
  if (taskType === "image") return { image_count: 1 };
  if (taskType === "avatar_clone" || taskType === "voice_clone") return { count: 1 };
  return null;
}

export const protocols = {
  openai_image: {
    decodeRequest: function (ctx) {
      const model = trimmed(ctx.model);
      if (!isDuomiImageModel(model)) throw new Error("unsupported image model: " + model);
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      const prompt = trimmed(req.prompt);
      if (!prompt) throw new Error("prompt is required");
      const requestBody = { model: model, prompt: prompt };
      if (trimmed(req.size)) requestBody.size = trimmed(req.size);
      if (trimmed(req.quality)) requestBody.quality = trimmed(req.quality);
      const images = [];
      const raw = [].concat(req.image === undefined ? [] : req.image, req.images === undefined ? [] : req.images);
      for (let i = 0; i < raw.length; i++) {
        const url = trimmed(typeof raw[i] === "string" ? raw[i] : raw[i] && raw[i].url);
        if (url) images.push(url);
      }
      if (images.length) requestBody.images = images;
      return { kind: "submit", model: model, action: images.length ? "image_to_image" : "text_to_image", requestBody: requestBody };
    },
    render: function (ctx, task) {
      const row = task && task.data && typeof task.data === "object" ? task.data : {};
      const url = trimmed(task && task.url) || duomiImageURL(row) || trimmed(row.image_url);
      return { created: task && task.created_at ? task.created_at : 0, data: url ? [{ url: url }] : [] };
    },
  },
};
