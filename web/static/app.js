// Midad's interface. It talks to the shell, which owns the window, the file
// dialogs and the core process. Nothing here starts a server or opens a page.

const TOKEN = new URLSearchParams(location.search).get("t") || "";

const I18N = {
  en: {
    newFile: "New file", library: "Library", dropTitle: "Drop a video or audio file",
    dropBody: "MP4, MKV, MOV, MP3, M4A, WAV, FLAC, OGG. Nothing is uploaded: it is transcribed on this machine.",
    chooseFile: "Choose a file", record: "Record", language: "Language", model: "Model",
    quality: "Line length", auto: "Detect automatically", cancel: "Cancel", queue: "Waiting",
    settings: "Settings", models: "Models",
    modelsHint: "Transcription runs on this machine. A bigger model is slower: small costs about three times base for the same audio on one core.",
    subtitles: "Subtitles", rtlMarks: "Mark right-to-left lines for players", interface: "Interface",
    uiLanguage: "Language", ai: "AI", about: "About",
    libraryEmpty: "Nothing here yet. Your transcripts stay on this machine.",
    source: "Source code", speed: "Speed",
    speedHint: "Transcribe one file and see how fast this computer is. The report can be saved and sent.",
    measure: "Measure this PC", saveReport: "Save report",
    fastDecode: "Faster, a little rougher",
    fastHint: "Skips the extra decode passes: about 20% faster on our test clip, and there it got one word and one web address wrong. Off by default.",
    extract: "Extracting the audio", load: "Loading the model", transcribe: "Transcribing",
    save: "Saving", download: "Downloading", probe: "Reading the file",
    detect: "Detecting the language",
    modelsTab: "Models", modelsTitle: "Models",
    modelsIntro: "A model is downloaded once and then works offline forever. Nothing is uploaded, and nothing is fetched while a file is being transcribed.",
    modelsFoot: "Downloaded models live in your own folder. You never need to open it.",
    downloadBtn: "Download", downloading: "Downloading", ready: "Ready",
    included: "Included with Midad", remove: "Remove", retry: "Try again",
    resume: "Continue", stopped: "Stopped", chooseAnother: "Choose another model",
    notDownloaded: "not downloaded", spaceUsed: "downloaded",
    logTitle: "Log", logHint: "If something goes wrong, this file says what the app was doing.",
    openLog: "Open the log", modelNeeded: "This model is not on this computer yet.",
    downloadThen: "Download it and continue", cancelling: "Stopping",
  },
  ar: {
    newFile: "ملف جديد", library: "المكتبة", dropTitle: "أفلت ملف فيديو أو صوت",
    dropBody: "MP4 و MKV و MOV و MP3 و M4A و WAV و FLAC و OGG. لا يُرفع أي شيء: التفريغ يجري على هذا الجهاز.",
    chooseFile: "اختر ملفاً", record: "تسجيل", language: "اللغة", model: "النموذج",
    quality: "طول السطر", auto: "تعرّف تلقائي", cancel: "إلغاء", queue: "في الانتظار",
    settings: "الإعدادات", models: "النماذج",
    modelsHint: "التفريغ يجري على هذا الجهاز. النموذج الأكبر أبطأ: يكلّف small نحو ثلاثة أضعاف base لنفس الصوت على نواة واحدة.",
    subtitles: "الترجمة", rtlMarks: "تمييز الأسطر العربية للمشغلات", interface: "الواجهة",
    uiLanguage: "اللغة", ai: "الذكاء الاصطناعي", about: "حول",
    libraryEmpty: "لا يوجد شيء بعد. نصوصك تبقى على هذا الجهاز.",
    source: "الشيفرة المصدرية", speed: "السرعة",
    speedHint: "فرّغ ملفاً واحداً لترى سرعة هذا الجهاز. يمكن حفظ التقرير وإرساله.",
    measure: "قياس هذا الجهاز", saveReport: "حفظ التقرير",
    extract: "استخراج الصوت", load: "تحميل النموذج", transcribe: "جارٍ التفريغ",
    save: "الحفظ", download: "التحميل", probe: "قراءة الملف",
    detect: "التعرّف على اللغة",
    modelsTab: "النماذج", modelsTitle: "النماذج",
    modelsIntro: "يُنزَّل النموذج مرة واحدة ثم يعمل دون إنترنت. لا يُرفع شيء، ولا يُنزَّل شيء أثناء التفريغ.",
    modelsFoot: "النماذج المنزَّلة في مجلدك الخاص. لا حاجة لفتحه أبداً.",
    downloadBtn: "تنزيل", downloading: "جارٍ التنزيل", ready: "جاهز",
    included: "مرفق مع مداد", remove: "إزالة", retry: "أعد المحاولة",
    resume: "متابعة", stopped: "توقّف", chooseAnother: "اختر نموذجاً آخر",
    notDownloaded: "غير منزَّل", spaceUsed: "منزَّل",
    logTitle: "السجل", logHint: "إن حدث خطأ، يبيّن هذا الملف ما كان التطبيق يفعله.",
    openLog: "افتح السجل", modelNeeded: "هذا النموذج غير موجود على هذا الجهاز بعد.",
    downloadThen: "نزّله ثم تابع", cancelling: "جارٍ الإيقاف",
  },
};

const state = {
  lang: "auto", model: "base", chars: 42, rtl: true, ui: "en", fast: false,
  env: null, job: null, transcript: null, startedAt: 0,
  models: [],
  // One entry per model being downloaded, keyed by name: { job, percent, detail,
  // error, stopping }. Kept in the page rather than read back from the core on
  // every repaint, so closing the settings sheet does not lose the progress.
  downloads: {},
  // A file waiting for the model it needs. Set when the download starts, used
  // when it finishes: that is the "download it and carry on" path that 0.1.5
  // promised on the screen and never wired.
  afterDownload: null,
};

const $ = (id) => document.getElementById(id);
const t = (key) => (I18N[state.ui] && I18N[state.ui][key]) || I18N.en[key] || key;

function send(payload) {
  const message = JSON.stringify({ ...payload, token: TOKEN });
  if (window.ipc && window.ipc.postMessage) window.ipc.postMessage(message);
}

// The shell calls this with core events and its own notices.
window.__midad = function (data) {
  if (typeof data === "string") {
    try { data = JSON.parse(data); } catch { return; }
  }
  switch (data.event) {
    case "ready": onEnv(data.result); break;
    case "env": onEnv(data.result); break;
    case "picked":
      if (!data.path) break;
      if (state.pickMode === "bench") { state.pickMode = null; runBench(data.path); }
      else startTranscribe(data.path);
      break;
    case "dropped": if (data.paths && data.paths.length) startTranscribe(data.paths[0]); break;
    case "progress": onProgress(data); break;
    case "result": onResult(data); break;
    case "error": onError(data); break;
    case "jobs": renderQueue(data.result); break;
    case "toast": toast(data.message, data.error); break;
    case "needs-model": showNeedsModel(data.result || {}); break;
    default: break;
  }
};

// A line next to the dropdown, aimed at the choice rather than at the diagnosis:
// the interface says what to do, the measurements live in docs/measurements.md.
// A language with no entry needs no advice.
const LANG_NOTES = {
  fa: "Pick this rather than Auto. The bundled model gets the script right and the words roughly.",
  he: "Pick this rather than Auto for the best Hebrew result.",
  hi: "Pick this rather than Auto for the best Hindi result.",
  uk: "Pick this rather than Auto for the best Ukrainian result.",
  ur: "Pick this rather than Auto for the best Urdu result.",
  tr: "Pick this rather than Auto. Runs on whisper, not the Arabic engine.",
  sw: "Pick this rather than Auto for the best Swahili result.",
};

// syncModelForLanguage keeps the model control honest about what will run: with
// Arabic chosen the Arabic engine runs whatever the model list says, so the
// control shows that and stops taking input.
function syncModelForLanguage() {
  const sel = $("sel-model");
  const hint = $("model-hint");
  if (!sel) return;
  if (state.lang === "ar") {
    sel.dataset.whisper = state.model;
    sel.value = "cohere-nano";
    sel.disabled = true;
    if (hint) {
      hint.textContent = "Arabic always runs on the Arabic engine, so the model above does not apply.";
      hint.hidden = false;
    }
    return;
  }
  sel.disabled = false;
  if (sel.dataset.whisper) state.model = sel.dataset.whisper;
  sel.value = state.model;
  if (hint) hint.hidden = true;
}

// el is the three lines of DOM building this page does over and over.
function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function mb(bytes) {
  if (!bytes) return "0 MB";
  if (bytes >= 1 << 30) return `${(bytes / (1 << 30)).toFixed(1)} GB`;
  return `${Math.round(bytes / (1 << 20))} MB`;
}

function modelByName(name) {
  return state.models.find((m) => m.name === name) || null;
}

// The catalog carries its words in both languages, so an Arabic window is not
// an English list with an Arabic heading.
function modelLabel(m) {
  if (!m) return "";
  return (state.ui === "ar" && m.labelAr) || m.label || m.name;
}

function modelNote(m) {
  if (!m) return "";
  return (state.ui === "ar" && m.noteAr) || m.note || "";
}

function modelOfJob(job) {
  for (const name of Object.keys(state.downloads)) {
    if (state.downloads[name].job === job) return name;
  }
  return "";
}

// showNeedsModel is the screen a person gets when the model they need is not on
// this computer. In 0.1.5 it said "download it in Settings" and gave them
// nothing to press, which is the dead end he reported. It now carries the
// download, and it carries on with the file when the download finishes.
function showNeedsModel(info) {
  const name = info.model || "base";
  const m = modelByName(name) || { label: name, sizeMb: info.sizeMb || 0 };
  const label = modelLabel(m);
  showView("job");
  $("job-name").textContent = `${label} · ${m.sizeMb} MB`;
  $("job-stage").textContent = t("modelNeeded");
  $("job-percent").textContent = "";
  $("job-detail").textContent = `${label} is ${m.sizeMb} MB and is downloaded once, then works offline.`;
  $("bar-fill").style.width = "0%";
  // Nothing is running yet, so there is nothing to cancel: the only choices are
  // the download and another model.
  $("btn-cancel").hidden = true;
  const choice = $("job-choice");
  choice.hidden = false;
  choice.innerHTML = "";
  const get = el("button", "primary", `${t("downloadBtn")} · ${m.sizeMb} MB`);
  get.onclick = () => {
    choice.hidden = true;
    $("job-stage").textContent = t("downloading");
    state.watchDownload = name;
    downloadModel(name, { then: { path: state.lastPath || info.path, lang: info.lang || state.lang } });
  };
  const other = el("button", "ghost", t("chooseAnother"));
  other.onclick = () => { showView("models"); send({ id: ++nextId, cmd: "env" }); };
  choice.append(get, other);
}

// showDownloadPrompt is the dropdown's version of the same thing: a model that
// is not here yet gets one line and one button rather than failing later.
function showDownloadPrompt(name) {
  const hint = $("model-hint");
  const m = modelByName(name);
  if (!hint || !m) return;
  hint.hidden = false;
  hint.innerHTML = "";
  const label = modelLabel(m);
  hint.append(el("span", "", `${label} is ${m.sizeMb} MB and is not on this computer yet. `));
  const get = el("button", "link", t("downloadBtn"));
  get.onclick = () => {
    hint.hidden = true;
    state.watchDownload = name;
    downloadModel(name, {});
  };
  hint.append(get);
}

// downloadModel starts a download and keeps its progress in the page, so the
// row can show a bar instead of the word "Downloading" with nothing behind it.
function downloadModel(name, opts) {
  const m = modelByName(name);
  state.downloads[name] = { percent: 0, detail: "", error: "", stopping: false };
  if (opts && opts.then) state.afterDownload = { ...opts.then, model: name };
  const id = ++nextId;
  pending.set(id, { kind: "model", model: name });
  send({ id, cmd: "download-model", model: name });
  renderModels();
  const label = m ? modelLabel(m) : name;
  if (state.watchDownload === name) {
    $("job-name").textContent = `${label} · ${m ? m.sizeMb : ""} MB`;
    $("job-stage").textContent = t("downloading");
  } else {
    toast(`${t("downloading")}: ${label}`);
  }
}

function showLangHint() {
  const el = $("lang-hint");
  if (!el) return;
  el.textContent = LANG_NOTES[state.lang] || "";
  el.hidden = !LANG_NOTES[state.lang];
}

// The language a person picked for a kind of file is remembered, so a folder of
// Arabic recordings does not ask again for every one of them.
function rememberLanguage(path, lang) {
  if (!lang || lang === "auto") return;
  const ext = (path.split(".").pop() || "").toLowerCase();
  try {
    const map = JSON.parse(localStorage.getItem("midad.langByExt") || "{}");
    map[ext] = lang;
    localStorage.setItem("midad.langByExt", JSON.stringify(map));
  } catch {}
}

function rememberedLanguage(path) {
  const ext = (path.split(".").pop() || "").toLowerCase();
  try {
    const map = JSON.parse(localStorage.getItem("midad.langByExt") || "{}");
    return map[ext] || "";
  } catch { return ""; }
}

function onEnv(env) {
  if (!env) return;
  state.env = env;
  const select = $("sel-model");
  const models = env.models || [];
  state.models = models;
  select.innerHTML = "";
  for (const m of models) {
    // The Arabic engine is not a whisper model and does not belong in the
    // model choice; it gets its own entry below.
    if (m.name === "cohere-nano") continue;
    const opt = document.createElement("option");
    opt.value = m.name;
    // Every model is listed, downloaded or not: a list that hides what is
    // missing is a list a person cannot get anything from. A model that is not
    // here says so, and choosing it offers the download.
    opt.textContent = `${m.label || m.name} · ${m.sizeMb} MB${m.downloaded ? "" : " · " + t("notDownloaded")}`;
    select.appendChild(opt);
  }
  // The Arabic engine is not a whisper model and is not chosen by the model
  // control: it runs because the language is Arabic. It gets its own entry so
  // the two controls cannot disagree about what will run.
  const cohere = models.find((m) => m.name === "cohere-nano");
  const arOpt = document.createElement("option");
  arOpt.value = "cohere-nano";
  arOpt.textContent = cohere && cohere.downloaded
    ? `Arabic engine · ${cohere.sizeMb} MB`
    : "Arabic engine · " + t("notDownloaded");
  select.appendChild(arOpt);
  if (models.some((m) => m.name === state.model && m.downloaded)) select.value = state.model;
  else if (select.options.length) state.model = select.value;
  syncModelForLanguage();
  const missing = [];
  if (!env.whisper) missing.push("whisper-cli");
  if (!env.ffmpeg) missing.push("ffmpeg");
  $("drop-hint").textContent = missing.length
    ? `This build is missing ${missing.join(" and ")}, so it cannot transcribe. Reinstall Midad.`
    : "";
  renderModels();
}

// renderModels draws one row per model, in one place, from what the core last
// said plus what the page knows about downloads in flight.
function renderModels() {
  const list = $("model-list");
  if (!list) return;
  list.innerHTML = "";
  let used = 0;
  for (const m of state.models) {
    if (m.downloaded) used += m.bytes || 0;
    list.appendChild(modelRow(m));
  }
  const foot = $("models-foot");
  if (foot) {
    foot.innerHTML = "";
    if (used > 0) {
      // Isolated from the sentence around it: without this the number jumps to
      // the other end of the line in the Arabic window.
      foot.append(el("bdi", "", `${mb(used)} ${t("spaceUsed")}`), el("span", "", " · "));
    }
    foot.append(el("span", "", t("modelsFoot")));
  }
}

function modelRow(m) {
  const li = el("li", "model-row");
  const left = el("div", "m-main");
  const name = el("div", "m-name");
  // The size is isolated: in the Arabic window "528 MB" otherwise puts its
  // number on the wrong side of the words.
  name.append(el("span", "", modelLabel(m)), el("span", "", " · "), el("bdi", "", `${m.sizeMb} MB`));
  left.append(name, el("div", "m-note", modelNote(m)));

  const dl = state.downloads[m.name];
  if (dl && !dl.error) {
    // A download is drawn under the name rather than beside it: the bar needs
    // the width, and it is the thing being watched.
    const bar = el("div", "bar m-bar");
    const fill = el("div", "bar-fill");
    fill.style.width = `${dl.percent || 0}%`;
    bar.appendChild(fill);
    const meta = el("div", "m-dl");
    const line = el("span", "m-note", `${dl.percent || 0}%${dl.detail ? " · " + dl.detail : ""}`);
    const stop = el("button", "ghost", dl.stopping ? t("cancelling") : t("cancel"));
    stop.disabled = !!dl.stopping;
    stop.onclick = () => {
      if (!dl.job) return;
      dl.stopping = true;
      send({ cmd: "cancel", jobId: dl.job });
      renderModels();
    };
    meta.append(line, stop);
    left.append(bar, meta);
    li.appendChild(left);
    return li;
  }

  const side = el("div", "m-side");
  if (dl && dl.error) {
    side.append(
      el("div", "m-note err", dl.error),
      modelButton(t("retry"), () => downloadModel(m.name, {})),
    );
  } else if (m.downloaded) {
    side.append(el("div", "m-chip", m.bundled ? t("included") : `${t("ready")} · ${mb(m.bytes)}`));
    // Only a model that was downloaded can be removed: the bundled one belongs
    // to the installer, and deleting it would make an upgrade look broken.
    if (!m.bundled) {
      side.append(modelButton(t("remove"), () => {
        if (!confirm(`${t("remove")} ${modelLabel(m)} (${m.sizeMb} MB)?`)) return;
        const id = ++nextId;
        pending.set(id, { kind: "remove" });
        send({ id, cmd: "remove-model", model: m.name });
      }));
    }
  } else {
    side.append(modelButton(t("downloadBtn"), () => downloadModel(m.name, {})));
  }
  li.append(left, side);
  return li;
}

function modelButton(label, onclick) {
  const b = el("button", "ghost", label);
  b.onclick = onclick;
  return b;
}

let nextId = 1;
const pending = new Map();

function startTranscribe(path, lang, model) {
  const name = path.split(/[\\/]/).pop();
  $("btn-cancel").hidden = false;
  $("job-choice").hidden = true;
  state.lastPath = path;
  rememberLanguage(path, lang || state.lang);
  showView("job");
  $("job-name").textContent = name;
  $("job-stage").textContent = t("probe");
  $("job-percent").textContent = "0%";
  $("bar-fill").style.width = "0%";
  $("job-detail").textContent = "";
  state.startedAt = Date.now();
  const id = ++nextId;
  pending.set(id, { kind: "transcribe" });
  send({ id, cmd: "transcribe", path, lang: lang || state.lang, model: model || state.model, fast: state.fast });
}

// The core sends its detail line in English, because the same line goes into
// the speed report and the log. The window says it in the interface language
// while the sentence is fixed, and passes it through untouched when it carries
// a number, a language code or an error: those must not be paraphrased.
const DETAIL = {
  en: {
    "reading the file": "reading the file",
    "extracting the audio track": "extracting the audio track",
    "loading the Arabic engine": "loading the Arabic engine",
    "saving the transcript": "saving the transcript",
  },
  ar: {
    "reading the file": "قراءة الملف",
    "extracting the audio track": "استخراج المسار الصوتي",
    "loading the Arabic engine": "تحميل المحرّك العربي",
    "saving the transcript": "حفظ النص",
  },
};
// Examples the core sends: loading the base model, transcribing with whisper,
// downloading the small model. The model and engine names stay as they are.
// Split on the fixed ends rather than matched with a pattern: the page check
// reads this file as code, and a pattern with a group in it looks like a call.
const DETAIL_PATTERNS = [
  { pre: "loading the ", post: " model", en: "loading the {0} model", ar: "تحميل نموذج {0}" },
  { pre: "transcribing with ", post: "", en: "transcribing with {0}", ar: "التفريغ بواسطة {0}" },
  { pre: "downloading the ", post: " model", en: "downloading the {0} model", ar: "تنزيل نموذج {0}" },
];

// The language names the detection line can carry, in the interface language.
// A name this table does not know is shown as the core sent it: a word the page
// cannot translate is still information, and hiding it would be worse.
const LANG_AR = {
  Arabic: "العربية", Chinese: "الصينية", Dutch: "الهولندية", English: "الإنجليزية",
  French: "الفرنسية", German: "الألمانية", Hebrew: "العبرية", Hindi: "الهندية",
  Italian: "الإيطالية", Japanese: "اليابانية", Korean: "الكورية", Persian: "الفارسية",
  Polish: "البولندية", Portuguese: "البرتغالية", Russian: "الروسية", Spanish: "الإسبانية",
  Swahili: "السواحيلية", Turkish: "التركية", Ukrainian: "الأوكرانية", Urdu: "الأردية",
};
const LANG_AR_BY_CODE = {
  ar: "العربية", de: "الألمانية", en: "الإنجليزية", es: "الإسبانية", fa: "الفارسية",
  fr: "الفرنسية", he: "العبرية", hi: "الهندية", it: "الإيطالية", ja: "اليابانية",
  ko: "الكورية", nl: "الهولندية", pl: "البولندية", pt: "البرتغالية", ru: "الروسية",
  sw: "السواحيلية", tr: "التركية", uk: "الأوكرانية", ur: "الأردية", zh: "الصينية",
};

// "Hebrew (67%)" as two pieces, or null when the line is not that shape.
function nameAndPercent(s) {
  if (!s.endsWith(")")) return null;
  const open = s.lastIndexOf(" (");
  if (open < 0) return null;
  return [s.slice(0, open), s.slice(open + 2, s.length - 1)];
}

// The detection line is a sentence about a language and a number, so it cannot
// live in a fixed table. These four are the shapes the core sends; anything
// else comes back empty and is shown as it arrived.
function detectText(detail) {
  const unsureEnd = "; letting the model decide";
  if (detail.startsWith("not sure this is ") && detail.endsWith(unsureEnd)) {
    const np = nameAndPercent(detail.slice(17, detail.length - unsureEnd.length));
    if (np) return "لست متأكداً أنها " + (LANG_AR[np[0]] || np[0]) + " (" + np[1] + ")؛ سيقرر النموذج";
  }
  const heard = "heard as ";
  if (detail.startsWith(heard)) {
    const np = nameAndPercent(detail.slice(heard.length));
    if (np) return "سُمعت كأنها " + (LANG_AR[np[0]] || np[0]) + " (" + np[1] + ")";
  }
  const found = "detected ";
  if (detail.startsWith(found)) {
    const np = nameAndPercent(detail.slice(found.length));
    if (np) return "تعرّفنا على " + (LANG_AR_BY_CODE[np[0]] || LANG_AR[np[0]] || np[0]) + " (" + np[1] + ")";
  }
  const sounds = "sounds Arabic, ";
  const soundsEnd = " sure; whisper, told Arabic";
  if (detail.startsWith(sounds) && detail.endsWith(soundsEnd)) {
    const p = detail.slice(sounds.length, detail.length - soundsEnd.length);
    return "تبدو عربية بثقة " + p + "؛ يُفرَّغ ب whisper مع إخباره أنها العربية";
  }
  return "";
}

function detailText(detail) {
  const exact = DETAIL[state.ui] && DETAIL[state.ui][detail];
  if (exact) return exact;
  if (state.ui === "ar") {
    const detected = detectText(detail);
    if (detected) return detected;
  }
  for (const r of DETAIL_PATTERNS) {
    const inner = detail.slice(r.pre.length, detail.length - r.post.length);
    if (detail.startsWith(r.pre) && detail.endsWith(r.post) && inner.length > 0) {
      return (state.ui === "ar" ? r.ar : r.en).replace("{0}", inner);
    }
  }
  return detail;
}

function onProgress(ev) {
  // A download reports on its own row, and on the job card when the job card is
  // what started it, so progress is visible wherever the person is standing.
  if (ev.stage === "download" && ev.job) {
    const name = modelOfJob(ev.job);
    if (name) {
      const dl = state.downloads[name];
      dl.percent = ev.percent || 0;
      dl.detail = ev.detail || "";
      renderModels();
      if (state.watchDownload === name) {
        const m = modelByName(name);
        $("job-stage").textContent = `${t("downloading")} ${m ? modelLabel(m) : name}`;
        $("job-percent").textContent = `${dl.percent}%`;
        $("bar-fill").style.width = `${dl.percent}%`;
        $("job-detail").textContent = dl.detail;
      }
      return;
    }
  }
  if (!state.job || ev.job) state.job = ev.job;
  const label = t(ev.stage) || ev.stage;
  $("job-stage").textContent = label;
  $("job-percent").textContent = `${ev.percent}%`;
  $("bar-fill").style.width = `${ev.percent}%`;
  if (ev.detail && ev.detail !== label) $("job-detail").textContent = detailText(ev.detail);
  const elapsed = Math.round((Date.now() - state.startedAt) / 1000);
  $("job-time").textContent = elapsed > 2 ? `${elapsed}s` : "";
}

function onResult(ev) {
  if (ev.job) {
    const result = ev.result;
    if (result && result.segments) {
      state.transcript = result;
      renderTranscript(result);
      showView("transcript");
      send({ id: ++nextId, cmd: "transcripts" });
    } else if (Array.isArray(result)) {
      // A download finished. The row becomes Ready, and a file that was waiting
      // for this model is transcribed now instead of asking him to start over.
      const name = modelOfJob(ev.job) || (state.afterDownload && state.afterDownload.model) || "";
      if (name) delete state.downloads[name];
      onEnv({ ...(state.env || {}), models: result });
      const m = name ? modelByName(name) : null;
      if (name) toast(`${m ? modelLabel(m) : name} ${t("ready")}`);
      if (name && state.afterDownload && state.afterDownload.model === name) {
        const next = state.afterDownload;
        state.afterDownload = null;
        state.watchDownload = null;
        if (next.path) startTranscribe(next.path, next.lang, name);
      }
      renderModels();
    }
    state.job = null;
    return;
  }
  const entry = pending.get(ev.id);
  pending.delete(ev.id);
  if (!entry) return;
  const r = ev.result || {};
  if (entry.kind === "model" && r.job) {
    // The core answers with the job it queued; keeping it is what lets a
    // progress line find the row it belongs to.
    const dl = state.downloads[entry.model];
    if (dl) {
      dl.job = r.job;
      renderModels();
    }
  } else if (entry.kind === "export") {
    if (r.files && r.files.length) toast(`Saved ${r.files.map((f) => f.split(/[\\/]/).pop()).join(", ")}`);
  } else if (Array.isArray(r)) {
    if (entry.kind === "jobs") {
      renderQueue(r);
    } else {
      // remove-model answers with the whole list, so the row disappears with
      // the file rather than after the next restart.
      onEnv({ ...(state.env || {}), models: r });
    }
  } else if (r.transcripts) {
    renderLibrary(r.transcripts);
  } else if (r.realTime !== undefined) {
    showBench(r);
  } else if (r.path && entry.kind === "save-report") {
    toast(`Saved ${r.path}`);
  }
}

function onError(ev) {
  if (ev.job) {
    const name = modelOfJob(ev.job);
    if (name) {
      // A stopped download keeps its .part file, so "Try again" continues
      // instead of paying for the whole model twice.
      const dl = state.downloads[name] || {};
      dl.error = ev.error || "stopped";
      state.downloads[name] = dl;
      state.watchDownload = null;
      state.afterDownload = null;
      renderModels();
      toast(`${t("stopped")}: ${dl.error}`, true);
      return;
    }
    $("job-stage").textContent = "Stopped";
    $("job-detail").textContent = ev.error || "";
    state.job = null;
  }
  toast(ev.error || "Something went wrong", true);
}

function renderTranscript(tr) {
  $("tr-name").textContent = tr.name || "Transcript";
  const mins = Math.round((tr.durationMs || 0) / 60000);
  // The engine is shown because Arabic runs on Cohere and everything else on
  // whisper, and a fallback has to be visible rather than guessed at.
  $("tr-meta").textContent = [tr.lang, tr.engine || tr.model, `${mins} min`, `${(tr.elapsedMs / 1000).toFixed(0)}s to transcribe`]
    .filter(Boolean).join(" · ");
  const lines = $("lines");
  lines.innerHTML = "";
  const rtl = /^ar|^he|^fa|^ur/.test(tr.lang || "");
  for (const seg of tr.segments || []) {
    const row = document.createElement("div");
    row.className = "line";
    row.dir = rtl ? "rtl" : "auto";
    const time = document.createElement("time");
    time.textContent = stamp(seg.from);
    const span = document.createElement("span");
    span.textContent = seg.text;
    row.append(time, span);
    row.onclick = () => { time.textContent = stamp(seg.from); };
    lines.appendChild(row);
  }
  const note = $("tr-note");
  if (note) {
    const text = noteText(tr);
    note.textContent = text;
    note.hidden = !text;
  }
}

// The transcript note arrives as facts as well as a sentence, so the Arabic
// interface can say it in Arabic. A note this table does not know falls back to
// the sentence the core wrote: English, but true, and never dropped.
const NOTE_AR = {
  "arabic-whisper": (name, conf) =>
    "عربية بثقة " + conf + "؛ فُرّغت ب whisper لا بالمحرّك العربي. إن بدا النص خطأً فاضبط اللغة يدوياً.",
  pinned: (name, conf) =>
    name + "، بثقة " + conf + "، ففُرّغت على أنها " + name + ". إن بدا النص خطأً فاضبط اللغة يدوياً.",
  unsure: (name, conf) =>
    "لم تكن اللغة واضحة: أقرب تخمين " + name + " بثقة " + conf + ". راجع النص واضبط اللغة إن بدا خطأً.",
  chosen: (name) => name + "، اخترتها بنفسك.",
};

function noteText(tr) {
  if (state.ui === "ar" && tr && tr.noteKind && NOTE_AR[tr.noteKind]) {
    const name = LANG_AR_BY_CODE[tr.noteLang] || LANG_AR[tr.noteLang] || tr.noteLang || "";
    const sentence = NOTE_AR[tr.noteKind](name, tr.noteConf || "");
    return tr.noteExtra ? sentence + " " + tr.noteExtra : sentence;
  }
  return (tr && tr.note) || "";
}

function stamp(ms) {
  const total = Math.max(0, Math.round((ms || 0) / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

function renderLibrary(list) {
  const ul = $("library-list");
  ul.innerHTML = "";
  $("library-empty").hidden = list.length > 0;
  for (const item of list) {
    const li = document.createElement("li");
    const main = document.createElement("div");
    main.className = "lib-main";
    const name = document.createElement("div");
    name.className = "lib-name";
    name.textContent = item.name || item.id;
    const meta = document.createElement("div");
    meta.className = "lib-meta";
    const when = item.createdAt ? new Date(item.createdAt).toLocaleString() : "";
    meta.textContent = [item.lang, item.model, when].filter(Boolean).join(" · ");
    const preview = document.createElement("div");
    preview.className = "lib-preview";
    preview.textContent = item.preview || "";
    main.append(name, meta, preview);
    li.appendChild(main);
    li.onclick = () => send({ id: ++nextId, cmd: "get", transcriptId: item.id });
    ul.appendChild(li);
  }
}

function renderQueue(jobs) {
  if (!Array.isArray(jobs)) return;
  // A download that was already running when this screen opened is picked up
  // here, so its row shows the bar rather than offering to start it again.
  for (const j of jobs) {
    if (j.kind !== "model" || !j.model) continue;
    const dl = state.downloads[j.model];
    if (!dl) {
      state.downloads[j.model] = {
        job: j.id, percent: j.percent || 0, detail: "",
        error: j.state === "failed" ? (j.error || t("stopped")) : "", stopping: false,
      };
    } else if (!dl.job) {
      dl.job = j.id;
    }
  }
  renderModels();
  const waiting = jobs.filter((j) => j.state === "queued" && j.kind !== "model");
  const box = $("queue");
  box.hidden = waiting.length === 0;
  const ul = $("queue-list");
  ul.innerHTML = "";
  for (const j of waiting) {
    const li = document.createElement("li");
    li.textContent = `${j.kind} · ${j.percent}%`;
    ul.appendChild(li);
  }
}

function showView(name) {
  for (const v of ["new", "job", "transcript", "library", "models"]) {
    $(`view-${v}`).hidden = v !== name;
  }
  document.querySelectorAll(".rail-btn").forEach((b) => b.classList.toggle("active", b.dataset.view === name));
}

// runBench asks the core to measure this machine on one file: the whole path,
// stage by stage, on the computer that matters rather than on the builder's.
function runBench(path) {
  const id = ++nextId;
  pending.set(id, { kind: "bench" });
  send({ id, cmd: "bench", path, lang: state.lang, model: state.model, fast: state.fast });
  $("bench-out").hidden = false;
  $("bench-out").textContent = "Measuring\u2026";
}

// showBench prints the report in the window, because a person should not have to
// open a file to find out how fast their own computer is.
function showBench(r) {
  const lines = [
    `file: ${r.file}`,
    `audio: ${r.audioS} s`,
    `total: ${r.totalS} s  (${r.realTime}x real time)`,
    `engine: ${r.engine}   threads: ${r.threads} of ${r.cores} cores   backend: ${r.backend || "cpu"}`,
    // Which decode ran, in words: the two settings differ by about a fifth of
    // the time and by a word or two of accuracy, and a report that does not say
    // which one it measured cannot be compared with another.
    `decode: ${r.fast ? "cheap (one beam, one candidate)" : "default (5 beams, best of 5)"}`,
    `words: ${r.words}`,
    "stages:",
    ...(r.stages || []).map((s) => `  ${s.stage}: ${s.seconds} s`),
  ];
  // Deciding the language is its own line, because on a short file it can be
  // most of the wait and it should not hide inside the total.
  if (r.listens) {
    const share = Math.round((r.detectPerAudio || 0) * 100);
    lines.push(`language: ${r.listens} listen${r.listens === 1 ? "" : "s"}, ${r.detectS} s (${share}% of the audio)`);
  }
  if (r.note) lines.push(`note: ${r.note}`);
  state.benchReport = lines.join("\n");
  $("bench-out").hidden = false;
  $("bench-out").textContent = state.benchReport;
  $("btn-bench-save").hidden = false;
}

function toast(message, isError) {
  const el = $("toast");
  el.textContent = message;
  el.classList.toggle("error", !!isError);
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 4200);
}

function applyUiLanguage() {
  document.documentElement.lang = state.ui;
  document.body.dir = state.ui === "ar" ? "rtl" : "ltr";
  // The name is Arabic in the Arabic interface: مداد, ink, the thing a
  // transcription turns sound into. The language decides, the same rule as
  // everywhere else in this page.
  const brand = document.querySelector(".brand .name");
  if (brand) brand.textContent = state.ui === "ar" ? "مداد" : "Midad";
  const about = $("about-version");
  if (about) about.textContent = state.ui === "ar"
    ? `مداد ${window.__midadVersion || ""} · MIT · من بلال مسكين`
    : `Midad ${window.__midadVersion || ""} · MIT · made by Bilal Meskine`;
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.dataset.i18n;
    if (I18N[state.ui][key]) el.textContent = I18N[state.ui][key];
  });
  // The model rows are built in the interface language, so switching it has to
  // redraw them rather than leave a list in the language it was built in.
  renderModels();
}

function wire() {
  applyUiLanguage();
  const about = $("about-version");


  $("btn-min").onclick = () => send({ cmd: "window", action: "minimise" });
  $("btn-max").onclick = () => send({ cmd: "window", action: "maximise" });
  $("btn-close").onclick = () => send({ cmd: "window", action: "close" });

  document.querySelectorAll(".rail-btn").forEach((b) => {
    b.onclick = () => {
      if (b.dataset.view === "library") send({ id: ++nextId, cmd: "transcripts" });
      // Opening Models asks the core twice: what is on disk, and what is
      // already downloading, so a download started a minute ago is not offered
      // again as if nothing had happened.
      if (b.dataset.view === "models") {
        send({ id: ++nextId, cmd: "env" });
        const id = ++nextId;
        pending.set(id, { kind: "jobs" });
        send({ id, cmd: "jobs" });
      }
      showView(b.dataset.view);
    };
  });

  $("btn-pick").onclick = () => send({ cmd: "pick-file" });
  const drop = $("drop");
  drop.ondragover = (e) => { e.preventDefault(); drop.classList.add("over"); };
  drop.ondragleave = () => drop.classList.remove("over");
  drop.ondrop = (e) => {
    e.preventDefault();
    drop.classList.remove("over");
    const files = [...(e.dataTransfer?.files || [])];
    if (files.length) send({ cmd: "open-path", path: files[0].path || files[0].name });
  };

  $("sel-lang").onchange = (e) => {
    state.lang = e.target.value;
    try { localStorage.setItem("midad.lang", state.lang); } catch {}
    showLangHint();
    syncModelForLanguage();
  };
  try {
    const saved = localStorage.getItem("midad.lang");
    if (saved) { state.lang = saved; $("sel-lang").value = saved; }
  } catch {}
  showLangHint();
  syncModelForLanguage();
  $("sel-model").onchange = (e) => { state.model = e.target.value; };
  document.querySelectorAll("#seg-chars button").forEach((b) => {
    b.onclick = () => {
      document.querySelectorAll("#seg-chars button").forEach((x) => x.classList.remove("active"));
      b.classList.add("active");
      state.chars = Number(b.dataset.chars);
    };
  });

  $("btn-cancel").onclick = () => { if (state.job) send({ cmd: "cancel", jobId: state.job }); };
  const exportAs = (format) => () => {
    if (!state.transcript) return;
    send({ id: ++nextId, cmd: "export", transcriptId: state.transcript.id, formats: [format], maxChars: state.chars, rtlMarks: state.rtl });
  };
  $("btn-srt").onclick = exportAs("srt");
  $("btn-vtt").onclick = exportAs("vtt");
  $("btn-txt").onclick = exportAs("txt");
  $("btn-md").onclick = exportAs("md");

  $("btn-settings").onclick = () => { $("settings").hidden = false; send({ id: ++nextId, cmd: "env" }); };
  $("btn-settings-close").onclick = () => { $("settings").hidden = true; };
  $("settings").onclick = (e) => { if (e.target === $("settings")) $("settings").hidden = true; };
  $("chk-rtl").onchange = (e) => { state.rtl = e.target.checked; };
  $("sel-ui").onchange = (e) => { state.ui = e.target.value; applyUiLanguage(); };
  $("btn-bench").onclick = () => {
    if (state.lastPath) { runBench(state.lastPath); return; }
    state.pickMode = "bench";
    send({ cmd: "pick-file" });
  };
  $("btn-bench-save").onclick = () => {
    if (!state.benchReport) return;
    const id = ++nextId;
    pending.set(id, { kind: "save-report" });
    send({ id, cmd: "save-text", text: state.benchReport, model: "midad-speed.txt" });
  };
  $("chk-fast").onchange = (e) => {
    state.fast = e.target.checked;
    try { localStorage.setItem("midad.fast", state.fast ? "1" : "0"); } catch {}
  };
  try { state.fast = localStorage.getItem("midad.fast") === "1"; } catch {}
  $("chk-fast").checked = state.fast;

  $("btn-source").onclick = () => send({ cmd: "open-url", url: "https://github.com/Bilalmesk/midad" });
  // With no console there is nowhere for a diagnostic to appear, so the file
  // that holds them has to be one press away.
  $("btn-log").onclick = () => send({ cmd: "open-log" });

  send({ id: ++nextId, cmd: "env" });
}

document.addEventListener("DOMContentLoaded", wire);
