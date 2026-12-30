/* llm-bench dashboard.
 * Works in two modes:
 *  - served by `llm-bench serve`: talks to the JSON API, can start runs;
 *  - as an exported report: window.BENCH_STATIC holds the runs, no server.
 */
(function () {
  "use strict";

  const STATIC = window.BENCH_STATIC || null;
  // Categories and levels come from the task library (/api/info, or the report's
  // embedded list); these are the defaults for older reports.
  let CATS = ["count", "reverse", "math", "sort", "logic", "json", "tool", "extract", "format", "convert"];
  let CAT_LABEL = {
    count: "Counting", reverse: "String ops", math: "Arithmetic", sort: "Sorting", logic: "Logic",
    json: "JSON output", tool: "Tool use", extract: "Extraction", format: "Formatting", convert: "Conversion",
  };
  let LEVELS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
  let PROFILE_NAME = { default: "Default" }; // profile id -> display name
  const MAX_COMPARE = 6;

  // ---------------------------------------------------------------- helpers
  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));
  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v == null || v === false) continue;
        if (k === "class") el.className = v;
        else if (k === "style") el.style.cssText = v;
        else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
        else if (k === "html") el.innerHTML = v;
        else el.setAttribute(k, v === true ? "" : v);
      }
    }
    for (const kid of kids.flat(Infinity)) {
      if (kid == null || kid === false) continue;
      el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
    }
    return el;
  }
  // a wrong answer that ran into the token cap: cut off, so not counted as a fail (or a pass)
  const isCapped = (r) => !!r && !r.skipped && !r.error && !r.pass && (r.done_reason === "length" || /-token cap/.test(r.reason || ""));
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const pct = (x) => (x == null || isNaN(x) ? "–" : Math.round(x * 100) + "%");
  const secs = (x) => (x == null || isNaN(x) ? "–" : x < 10 ? x.toFixed(1) + "s" : Math.round(x) + "s");
  const num = (x, d = 0) => (x == null || isNaN(x) ? "–" : x.toFixed(d));
  const css = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const store = {
    get(k, d) { try { const v = localStorage.getItem("llm-bench:" + k); return v == null ? d : JSON.parse(v); } catch (e) { return d; } },
    set(k, v) { try { localStorage.setItem("llm-bench:" + k, JSON.stringify(v)); } catch (e) { /* storage unavailable */ } },
  };
  async function api(path, opts) {
    const res = await fetch(path, opts);
    if (!res.ok) {
      let msg = res.status + " " + res.statusText;
      try { const j = await res.json(); if (j.error) msg = j.error; } catch (e) { /* not JSON */ }
      throw new Error(msg);
    }
    if (res.status === 204) return null;
    const type = res.headers.get("content-type") || "";
    return type.includes("json") ? res.json() : res.text();
  }
  // ---------------------------------------------------------------- icons (thin strokes, like SF Symbols)
  const ICONS = {
    plus: '<path d="M12 5v14M5 12h14"/>',
    play: '<path d="M8 5.5v13l10.5-6.5z"/>',
    clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
    star: '<path d="M12 3.8l2.5 5.2 5.7.8-4.1 4 1 5.6L12 16.7l-5.1 2.7 1-5.6-4.1-4 5.7-.8z"/>',
    bars: '<path d="M4 6.5h11M4 12h16M4 17.5h7"/>',
    radar: '<path d="M12 3.5l7.5 4.3v8.4L12 20.5l-7.5-4.3V7.8z"/><path d="M12 8.5l3.5 2v3.2L12 15.7l-3.5-2v-3.2z"/>',
    trend: '<path d="M4 7l5.5 5.5 3.5-3.5L20 16"/><path d="M20 11v5h-5"/>',
    gauge: '<path d="M4.5 17a7.5 7.5 0 1 1 15 0"/><path d="M12 17l3.5-5"/>',
    sliders: '<path d="M4 7.5h9M17 7.5h3M4 16.5h3M11 16.5h9"/><circle cx="15" cy="7.5" r="2"/><circle cx="9" cy="16.5" r="2"/>',
    grid: '<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>',
    list: '<path d="M9.5 7h10M9.5 12h10M9.5 17h10"/><path d="M5 7h.01M5 12h.01M5 17h.01" stroke-width="2.6"/>',
    sidebar: '<rect x="3.5" y="5" width="17" height="14" rx="3"/><path d="M9.5 5v14"/>',
    filter: '<path d="M4 7h16M7 12h10M10 17h4"/>',
    info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5.5"/><path d="M12 7.9h.01" stroke-width="2.4"/>',
    search: '<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>',
    moon: '<path d="M19.5 14.5A7.5 7.5 0 0 1 9.5 4.5a7.5 7.5 0 1 0 10 10z"/>',
    sun: '<circle cx="12" cy="12" r="3.8"/><path d="M12 3v2M12 19v2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M3 12h2M19 12h2M5.6 18.4L7 17M17 7l1.4-1.4"/>',
    display: '<rect x="3.5" y="4.5" width="17" height="11.5" rx="2"/><path d="M8.5 19.5h7M12 16v3.5"/>',
    chevron: '<path d="M7 10l5 5 5-5"/>',
    more: '<path d="M6 12h.01M12 12h.01M18 12h.01" stroke-width="2.8"/>',
    home: '<path d="M4.5 10.5L12 4.5l7.5 6"/><path d="M6.5 9v10h11V9"/><path d="M10 19v-5h4v5"/>',
    layers: '<path d="M12 4.5l8 4.2-8 4.2-8-4.2z"/><path d="M4 12.5l8 4.2 8-4.2"/><path d="M4 16.2l8 4.2 8-4.2"/>',
    check: '<path d="M5.5 12.5l4 4 9-9"/>',
  };
  function icon(name) {
    const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    for (const [k, v] of Object.entries({ viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": "1.7",
      "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" })) s.setAttribute(k, v);
    s.innerHTML = ICONS[name] || "";
    return s;
  }
  const reduceMotion = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

  // the results screens: one question each
  const SCREENS = [
    { id: "pick", label: "Pick", title: "Which model should I use?", icon: "star", compare: false },
    { id: "ranking", label: "Ranking", title: "How do they rank?", icon: "bars", compare: true },
    { id: "strengths", label: "Strengths", title: "What is each one good at?", icon: "radar", compare: true },
    { id: "breakdown", label: "Breakdown", title: "Where does it break down?", icon: "trend", compare: true },
    { id: "speed", label: "Speed", title: "What does accuracy cost in time?", icon: "gauge", compare: true },
    { id: "levers", label: "Levers", title: "Do thinking and examples help?", icon: "sliders", compare: false },
    { id: "answers", label: "Answers", title: "What did they actually answer?", icon: "grid", compare: true },
  ];
  // Stage mode steps through the screens in the order of the talk's live demo (slide 6)
  const STAGE_ORDER = ["ranking", "strengths", "pick", "answers"];

  // Wilson score interval: a 95% range for a pass rate of p out of n. It stays
  // inside 0–100% and is honest for small n (9/10 → 60–98%).
  function wilson(p, n, z = 1.96) {
    if (!n) return null;
    const ph = p / n, z2 = z * z, d = 1 + z2 / n;
    const c = (ph + z2 / (2 * n)) / d, w = (z * Math.sqrt((ph * (1 - ph)) / n + z2 / (4 * n * n))) / d;
    return [Math.max(0, c - w), Math.min(1, c + w)];
  }
  const rangeText = (ci) => (ci ? `${Math.round(ci[0] * 100)}–${Math.round(ci[1] * 100)}%` : "");
  function median(a) {
    if (!a.length) return null;
    const s = [...a].sort((x, y) => x - y), m = s.length >> 1;
    return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
  }

  // ---------------------------------------------------------------- categories & levels
  // applyCategories takes [{id, label}] in display order; categories only seen in
  // results are added later by noteCategories.
  function applyCategories(list) {
    if (!list || !list.length) return;
    const wasAll = !state || state.filters.cats.size >= CATS.length;
    const extra = CATS.filter((c) => !list.some((x) => x.id === c));
    CATS = list.map((x) => x.id).concat(extra);
    for (const x of list) CAT_LABEL[x.id] = x.label || CAT_LABEL[x.id] || x.id;
    if (state && wasAll) state.filters.cats = new Set(CATS);
  }
  function noteCategories(ids) {
    const all = state.filters.cats.size >= CATS.length;
    for (const id of ids) {
      if (CATS.includes(id)) continue;
      CATS.push(id);
      if (!CAT_LABEL[id]) CAT_LABEL[id] = id;
      if (all) state.filters.cats.add(id);
    }
  }
  function addLevels(levels) {
    const set = new Set(LEVELS);
    for (const l of levels) if (l > 0) set.add(Number(l));
    LEVELS = [...set].sort((a, b) => a - b);
  }

  // ---------------------------------------------------------------- state
  var state = { // var: applyCategories may run before this line is reached
    view: "results",
    screen: SCREENS.some((s) => s.id === store.get("screen", "pick")) ? store.get("screen", "pick") : "pick",
    stage: false,               // Stage mode: larger, calmer, arrow keys step through STAGE_ORDER
    lanes: null,                // live run: configuration -> answers so far
    level: 1,                   // the Level card's level
    graph: "strengths",         // the last Graphs sub-tab
    excluded: new Set(),        // configurations left out of the result (Choose models)
    homeBench: null,            // the bench Home ranks models on
    ollama: null,               // {ok, n}: whether Ollama answered at start
    runsMeta: [],               // list from the server
    loaded: new Map(),          // runId -> full run file
    selectedRuns: new Set(store.get("selectedRuns", [])),
    // profile: one task set at a time ("" = pick the newest run's), or "__all"
    filters: { profile: "", scoring: store.get("scoring", "strict"), levels: new Set(), cats: new Set(CATS), modes: new Set(), variants: new Set(), common: false },
    compare: [],                // config keys in comparison, in the order added
    slots: new Map(),           // config key -> colour slot 1..8 (follows the entity)
    sort: { key: "acc", asc: false },
    focus: null,
    matrixSel: null,
    explorer: { q: "", result: "all", config: "", limit: 150 },
    charts: {},
    info: null,
    active: null,               // live run meta
  };

  // ---------------------------------------------------------------- data model
  // With "All profiles" selected, the same model on two task sets is two rows.
  const allProfiles = () => state.filters.profile === "__all";
  const cfgKey = (r) => [r.provider || "ollama", r.model, r.mode || "default", r.variant || "plain"].join("|") +
    (allProfiles() ? "|" + (r.profile || "default") : "");
  const profileLabel = (id) => PROFILE_NAME[id || "default"] || id || "default";
  function cfgLabel(c, short) {
    const think = c.mode === "on" ? "thinking" : c.mode === "off" ? "no thinking" : "default thinking";
    const prompt = c.variant === "example" ? "example" : "plain";
    const prof = allProfiles() ? " · " + profileLabel(c.profile) : "";
    return short ? `${c.model} · ${c.mode} · ${prompt}${prof}` : `${c.model} · ${think} · ${prompt} prompt${prof}`;
  }

  function buildModel() {
    const tasks = new Map();
    const results = [];
    const runs = [];
    for (const id of state.selectedRuns) {
      const run = state.loaded.get(id);
      if (!run) continue;
      runs.push(run);
      // task ids are only unique within a profile: other profiles' ids become "profile/id"
      const qual = (profile, id) => (profile && profile !== "default" ? profile + "/" + id : id);
      for (const t of run.tasks || []) { const id = qual(t.profile, t.id); tasks.set(id, Object.assign({}, t, { id })); }
      for (const r of run.results || []) {
        const taskId = qual(r.profile, r.task_id);
        const t = tasks.get(taskId) || {};
        // scoring is chosen here once, so every chart and table follows the strict/lenient switch
        const hasLenient = r.lenient_pass != null;
        const lenient = state.filters.scoring === "lenient" && hasLenient;
        const pass = lenient ? !!r.lenient_pass : !!r.pass;
        // cut off by the token cap: kept and shown, but scored like a request error (left out of pass rates)
        const capped = isCapped(Object.assign({}, r, { pass }));
        results.push(Object.assign({}, r, {
          model_info: (run.model_info || {})[r.model] || null,
          strict_pass: !!r.pass, has_lenient: hasLenient, pass, capped,
          error: capped ? `cut off by the ${tokenCapOf(run, r.mode)}-token cap (not counted)` : r.error,
          task_id: taskId, profile: r.profile && r.profile !== "default" ? r.profile : "default", run_created: run.created,
          run_id: run.id, run_name: run.name,
          level: r.level || t.level || 0, category: r.category || t.category || "other",
          provider: r.provider || run.provider || "ollama", variant: r.variant || "plain", mode: r.mode || "default",
        }));
      }
    }
    noteCategories(new Set(results.map((r) => r.category)));
    addLevels(new Set(results.map((r) => r.level)));
    const profiles = [...new Set(results.map((r) => r.profile))];
    // the same profile run with different task versions (edited between runs) is worth a warning
    const versions = {};
    // newer runs fingerprint the whole bench and compare with each other; older ones fingerprinted only the
    // levels they ran, so they compare only with older runs of the same levels
    for (const run of runs) {
      const scope = run.task_sets_scope === "bench" ? "bench" : "levels " + ((run.settings && run.settings.levels) || []).join(",");
      for (const [p, hash] of Object.entries(run.task_sets || {})) (versions[p + "|" + scope] = versions[p + "|" + scope] || new Set()).add(hash);
    }
    const changed = [...new Set(Object.entries(versions).filter(([, set]) => set.size > 1).map(([k]) => k.split("|")[0]))];
    const f = state.filters;
    if (f.profile !== "__all" && !profiles.includes(f.profile)) {
      // default: the task set of the newest run
      const newest = [...results].sort((a, b) => String(b.run_created || "").localeCompare(String(a.run_created || "")))[0];
      f.profile = newest ? newest.profile : "default";
    }
    return { tasks, results, runs, profiles, changed };
  }

  function tokenCapOf(run, mode) {
    const st = (run && run.settings) || {};
    return (mode !== "off" && st.think_max_tokens) || st.max_tokens || "";
  }

  function stats(rows) {
    const s = { attempted: 0, passed: 0, errors: 0, skipped: 0, capHits: 0, secs: [], tok: 0, genSec: 0, tokCount: 0,
      byCat: {}, byLevel: {}, sources: new Set(), lenOk: 0, fmtOk: 0 };
    for (const r of rows) {
      if (r.skipped) { s.skipped++; continue; }
      if (r.capped) { s.capHits++; continue; } // cut off by the token cap: not an answer, not scored
      // Errors (rate limits, timeouts, requests never sent) are not answers:
      // they are counted separately and left out of every pass rate.
      if (r.error) { s.errors++; continue; }
      s.attempted++;
      if (r.pass) s.passed++;
      if (r.has_lenient && r.lenient_pass) { s.lenOk++; if (r.strict_pass) s.fmtOk++; }
      const c = (s.byCat[r.category] = s.byCat[r.category] || { p: 0, n: 0 });
      const l = (s.byLevel[r.level] = s.byLevel[r.level] || { p: 0, n: 0 });
      c.n++; l.n++;
      if (r.pass) { c.p++; l.p++; }
      s.secs.push(r.seconds || 0);
      s.tok += r.completion_tokens || 0;
      s.tokCount++;
      if (r.tokens_per_second > 0 && r.completion_tokens > 0) {
        s.genSec += r.completion_tokens / r.tokens_per_second;
        s.sources.add(r.tps_source || "eval");
      }
    }
    s.acc = s.attempted ? s.passed / s.attempted : null;
    s.format = s.lenOk ? s.fmtOk / s.lenOk : null; // right answers that also followed the format exactly
    s.ci = wilson(s.passed, s.attempted);
    s.avgSec = s.secs.length ? s.secs.reduce((a, b) => a + b, 0) / s.secs.length : null;
    s.medSec = median(s.secs);
    s.avgTok = s.tokCount ? s.tok / s.tokCount : null;
    s.tps = s.genSec > 0 ? s.tok / s.genSec : null;
    s.levels = Object.keys(s.byLevel).map(Number).sort((a, b) => a - b);
    return s;
  }

  // keepExcluded: also keep configurations left out in Choose models (so that card can list them)
  function filtered(model, keepExcluded) {
    const f = state.filters;
    let rows = model.results.filter((r) => (f.profile === "__all" || r.profile === f.profile) &&
      (f.levels.size === 0 || f.levels.has(r.level)) && f.cats.has(r.category) &&
      (f.modes.size === 0 || f.modes.has(r.mode)) && (f.variants.size === 0 || f.variants.has(r.variant)));
    if (!keepExcluded && state.excluded.size) rows = rows.filter((r) => !state.excluded.has(cfgKey(r)));
    if (f.common) {
      // keep only tasks every configuration answered
      const per = new Map();
      for (const r of rows) {
        if (r.skipped || r.error) continue;
        const k = cfgKey(r);
        if (!per.has(k)) per.set(k, new Set());
        per.get(k).add(r.task_id);
      }
      let common = null;
      for (const set of per.values()) common = common ? new Set([...common].filter((x) => set.has(x))) : new Set(set);
      rows = rows.filter((r) => common && common.has(r.task_id));
    }
    return rows;
  }

  function configsOf(rows) {
    const map = new Map();
    for (const r of rows) {
      const k = cfgKey(r);
      if (!map.has(k)) map.set(k, { key: k, provider: r.provider, model: r.model, mode: r.mode, variant: r.variant, profile: r.profile, info: r.model_info, rows: [] });
      if (!map.get(k).info && r.model_info) map.get(k).info = r.model_info;
      map.get(k).rows.push(r);
    }
    const out = [];
    for (const c of map.values()) {
      c.stats = stats(c.rows);
      if (c.stats.attempted > 0 || c.stats.errors > 0) out.push(c); // configs that were only skipped are hidden
    }
    out.sort((a, b) => (b.stats.acc ?? -1) - (a.stats.acc ?? -1) || (a.stats.avgSec ?? 1e9) - (b.stats.avgSec ?? 1e9));
    return out;
  }

  // colour slots follow the configuration, not its rank
  function slotFor(key) {
    if (state.slots.has(key)) return state.slots.get(key);
    const used = new Set(state.slots.values());
    for (let i = 1; i <= 8; i++) if (!used.has(i)) { state.slots.set(key, i); return i; }
    return null;
  }
  const colorOf = (key) => { const s = state.slots.get(key); return s ? css("--series-" + s) : css("--other"); };
  function toggleCompare(key) {
    const i = state.compare.indexOf(key);
    if (i >= 0) { state.compare.splice(i, 1); state.slots.delete(key); }
    else {
      if (state.compare.length >= MAX_COMPARE) { const old = state.compare.shift(); state.slots.delete(old); }
      state.compare.push(key); slotFor(key);
    }
    if (top() === "result") renderDashboard(); else renderCard(top());
  }

  // ---------------------------------------------------------------- tooltip
  const tip = $("#tooltip");
  function showTip(ev, html) {
    tip.innerHTML = html; tip.hidden = false;
    const pad = 14, w = tip.offsetWidth, hgt = tip.offsetHeight;
    let x = ev.clientX + pad, y = ev.clientY + pad;
    if (x + w > innerWidth - 8) x = ev.clientX - w - pad;
    if (y + hgt > innerHeight - 8) y = ev.clientY - hgt - pad;
    tip.style.left = x + "px"; tip.style.top = y + "px";
  }
  const hideTip = () => { tip.hidden = true; };
  function attachTip(el, html) {
    el.addEventListener("mousemove", (e) => showTip(e, typeof html === "function" ? html() : html));
    el.addEventListener("mouseleave", hideTip);
  }

  // ---------------------------------------------------------------- charts
  function chartDefaults() {
    if (!window.Chart) return;
    Chart.defaults.font.family = css("--font") || "system-ui";
    Chart.defaults.font.size = state.stage ? 16 : 13;
    Chart.defaults.color = css("--ink-2");
    Chart.defaults.borderColor = css("--grid");
    Chart.defaults.animation = { duration: 250 };
    Chart.defaults.plugins.tooltip.backgroundColor = css("--ink");
    Chart.defaults.plugins.tooltip.titleColor = css("--surface");
    Chart.defaults.plugins.tooltip.bodyColor = css("--surface");
    Chart.defaults.plugins.tooltip.padding = 10;
    Chart.defaults.plugins.tooltip.cornerRadius = 8;
    Chart.defaults.plugins.tooltip.boxPadding = 4;
    Chart.defaults.plugins.legend.labels.usePointStyle = true;
    Chart.defaults.plugins.legend.labels.boxWidth = 8;
    Chart.defaults.plugins.legend.labels.boxHeight = 8; // the legend dots' size
  }
  function draw(id, config) {
    if (!window.Chart) return;
    if (state.charts[id]) state.charts[id].destroy();
    delete state.charts[id];
    const el = document.getElementById(id);
    if (!el) return;
    const box = el.parentElement;
    if (box && (!box.clientWidth || !box.clientHeight)) {
      // drawn while its card or tab is still hidden (0 × 0): Chart.js can stay blank until a window
      // resize, so wait until the box has a size, then draw
      if (box._waitDraw) box._waitDraw.disconnect();
      const ro = new ResizeObserver(() => {
        if (!box.clientWidth || !box.clientHeight) return;
        ro.disconnect(); box._waitDraw = null;
        if (!state.charts[id] && document.getElementById(id) === el) state.charts[id] = new Chart(el, config);
      });
      box._waitDraw = ro;
      ro.observe(box);
      return;
    }
    if (box && box._waitDraw) { box._waitDraw.disconnect(); box._waitDraw = null; }
    state.charts[id] = new Chart(el, config);
  }
  const alpha = (hex, a) => {
    const m = /^#?([0-9a-f]{6})$/i.exec(hex);
    if (!m) return hex;
    const n = parseInt(m[1], 16);
    return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`;
  };

  // ---------------------------------------------------------------- dashboard
  let MODEL = null;
  let CONFIGS = [];

  let ROWS = [];
  // each tab draws only when shown: charts in hidden tabs would measure 0 × 0
  const SCREEN_RENDER = {
    pick: () => { renderRecommendation(); renderKpis(ROWS); },
    ranking: () => renderLeaderboard(),
    strengths: () => { renderCatHeat(); renderRadar(); },
    breakdown: () => { renderLevels(); renderFocus(); },
    speed: () => { renderScatter(); renderSpeed(); },
    levers: () => renderEffects(ROWS),
    answers: () => { renderPerfList(); renderMatrix(ROWS); renderExplorer(ROWS); },
  };
  // Result tabs: Graphs groups four screens
  const GRAPH_TABS = [["strengths", "Strengths"], ["breakdown", "Difficulty"], ["speed", "Speed"], ["levers", "Levers"]];
  const RESULT_TABS = [["pick", "Pick"], ["ranking", "Ranking"], ["graphs", "Graphs"], ["answers", "Answers"]];
  const tabOf = (screen) => (GRAPH_TABS.some(([id]) => id === screen) ? "graphs" : screen);

  // computeDashboard builds the model, rows and configurations for the ticked runs, without drawing
  function computeDashboard() {
    if (!MODEL) MODEL = buildModel();
    if (!MODEL.results.length) { ROWS = []; CONFIGS = []; return false; }
    const rows = filtered(MODEL);
    ROWS = rows;
    MATRIX = null; // rebuilt by the task matrix
    CONFIGS = configsOf(rows);
    // keep the comparison valid
    const keys = new Set(CONFIGS.map((c) => c.key));
    state.compare = state.compare.filter((k) => keys.has(k));
    for (const k of [...state.slots.keys()]) if (!state.compare.includes(k)) state.slots.delete(k);
    if (!state.compare.length && CONFIGS.length) {
      // default: the best four among configurations that ran at least half as many tasks as the widest one
      const most = Math.max(...CONFIGS.map((c) => c.stats.attempted));
      for (const c of CONFIGS.filter((x) => x.stats.attempted >= most / 2).slice(0, 4)) { state.compare.push(c.key); slotFor(c.key); }
    }
    if (!state.focus || !keys.has(state.focus)) state.focus = state.compare[0] || (CONFIGS[0] && CONFIGS[0].key);
    return true;
  }

  function renderDashboard() {
    const empty = $("#dash-empty"), body = $("#dash-body");
    MODEL = MODEL || buildModel();
    renderFilters();
    const has = computeDashboard();
    renderResultHead();
    if (!has) {
      body.hidden = true; empty.hidden = false;
      renderWelcome();
      $("#compare-chips").innerHTML = "";
      $("#dash-warn").hidden = true;
      renderFilterTokens();
      syncSubbar();
      if (POP.refresh) POP.refresh();
      return;
    }
    empty.hidden = true; body.hidden = false;
    const warn = $("#dash-warn");
    const changed = (MODEL.changed || []).filter((p) => state.filters.profile === "__all" || p === state.filters.profile);
    warn.hidden = !changed.length;
    warn.innerHTML = "";
    if (changed.length) warn.append(h("span", null, `The ticked runs used different versions of the ${changed.map(profileLabel).join(", ")} bench${changed.length > 1 ? "es" : ""} (tasks were edited between runs). Compare with care.`),
      state.filters.common ? null : h("button", { type: "button", class: "mini", onclick: () => { state.filters.common = true; rerender(); } }, "Common tasks only"));
    chartDefaults();
    renderCompareChips();
    renderFilterTokens();
    renderScreen();
    if (POP.refresh) POP.refresh();
  }
  function renderScreen() {
    for (const s of $$(".screen")) s.classList.toggle("active", s.dataset.screen === state.screen);
    syncSubbar();
    if (!MODEL || !MODEL.results.length) return;
    if (document.documentElement.classList.contains("print-all")) Object.values(SCREEN_RENDER).forEach((f) => f());
    else SCREEN_RENDER[state.screen]();
  }
  function syncSubbar() {
    const res = MODEL && MODEL.results.length > 0;
    const scr = SCREENS.find((s) => s.id === state.screen) || {};
    $("#compare-chips").hidden = !(res && scr.compare);
    $("#filter-tokens").hidden = !res;
  }
  // switch Result tab (or Graphs sub-tab)
  function setScreen(s) {
    if (!SCREENS.some((x) => x.id === s)) return;
    state.screen = s;
    if (tabOf(s) === "graphs") state.graph = s;
    store.set("screen", s);
    renderDashboard();
    $("#result-body").scrollTop = 0;
    renderStageHud();
    if (top() === "result") { try { history.replaceState(null, "", "#" + routeOf("result")); } catch (e) { /* file URL */ } }
  }
  // the Result card's header: on Pick the answer is the title; on the other tabs, the question the tab answers
  function renderResultHead() {
    const n = MODEL ? MODEL.runs.length : 0;
    const set = state.filters.profile === "__all" ? "all benches" : profileLabel(state.filters.profile);
    $("#result-crumb").textContent = `Result · ${set} · ${n} run${n === 1 ? "" : "s"}`;
    const tool = !STATIC && toolOf(state.filters.profile);
    $("#result-tool").replaceChildren(...(tool ? [saveResults(tool.id, "Save results", "pill-btn"), copyResults(tool.id, "Copy results", "pill-btn")] : []));
    renderResultTitle();
    const tabs = $("#result-tabs");
    tabs.innerHTML = "";
    for (const [id, label] of RESULT_TABS) {
      const on = tabOf(state.screen) === id;
      tabs.append(h("button", { type: "button", role: "tab", "aria-selected": on ? "true" : "false", class: "tab-pill" + (on ? " on" : ""),
        onclick: () => setScreen(id === "graphs" ? state.graph || "strengths" : id) }, label));
    }
    const g = $("#graph-tabs");
    g.hidden = tabOf(state.screen) !== "graphs" || !(MODEL && MODEL.results.length);
    g.innerHTML = "";
    for (const [id, label] of GRAPH_TABS) g.append(h("button", { type: "button", "aria-pressed": state.screen === id ? "true" : "false", onclick: () => setScreen(id) }, label));
    $("#result-tabs").hidden = !(MODEL && MODEL.results.length);
  }
  function renderResultTitle() {
    const t = $("#result-title");
    if (!MODEL || !MODEL.results.length) { t.textContent = "No runs ticked yet."; return; }
    if (state.filters.profile === "__all") { t.textContent = "All benches, side by side."; return; }
    if (tabOf(state.screen) !== "pick") { const sc = SCREENS.find((x) => x.id === state.screen); t.textContent = sc ? sc.title : ""; return; }
    const P = computePick();
    t.textContent = P.ok.length ? `Use ${P.ok[0].c.model}.` : P.cands.length ? "Nothing fits your limits." : "No answers in these filters.";
  }

  // no runs ticked: say what to do next
  function renderWelcome() {
    const box = $("#dash-empty");
    box.innerHTML = "";
    if (STATIC) { box.append(h("div", { class: "t-title" }, "This report contains no results.")); return; }
    box.append(h("div", { class: "t-title" }, state.runsMeta.length ? "Choose the runs to look at." : "Run a bench first."),
      h("div", null, state.runsMeta.length ? "Open a run from Results, or combine several in Custom view." : "Press ＋ in the dock, pick models, and start."),
      h("div", { class: "actions" },
        state.runsMeta.length ? h("button", { type: "button", class: "primary", onclick: () => setStack(["home", "runs"]) }, "Your runs") : null,
        h("button", { type: "button", onclick: () => setStack(["home", "run"]) }, "Run a bench")));
  }

  // active filters as removable tokens next to the compare chips
  function renderFilterTokens() {
    const box = $("#filter-tokens");
    box.innerHTML = "";
    const f = state.filters, toks = [];
    if (f.scoring === "lenient") toks.push(["Lenient scoring", () => { f.scoring = "strict"; store.set("scoring", "strict"); MODEL = null; }]);
    if (f.levels.size) toks.push([levelSpan([...f.levels].sort((a, b) => a - b)), () => f.levels.clear()]);
    if (f.modes.size) toks.push(["Thinking " + [...f.modes].join(", "), () => f.modes.clear()]);
    if (f.variants.size) toks.push([[...f.variants].join(", ") + " prompt", () => f.variants.clear()]);
    if (f.cats.size < CATS.length) {
      // name only the categories of the selected runs: other benches' ones stay ticked in the background
      const inRuns = new Set(MODEL ? MODEL.results.filter((r) => f.profile === "__all" || r.profile === f.profile).map((r) => r.category) : CATS);
      const on = CATS.filter((c) => f.cats.has(c) && inRuns.has(c));
      if (on.length < CATS.filter((c) => inRuns.has(c)).length)
        toks.push([on.length <= 2 ? on.map((c) => CAT_LABEL[c] || c).join(", ") || "no categories" : `${on.length} categories`, () => CATS.forEach((c) => f.cats.add(c))]);
    }
    if (f.common) toks.push(["Common tasks only", () => { f.common = false; }]);
    if (state.excluded.size) toks.push([`${state.excluded.size} hidden`, () => state.excluded.clear()]);
    for (const [label, clear] of toks) box.append(h("span", { class: "token" }, label,
      h("button", { type: "button", title: "Remove this filter", "aria-label": "Remove filter " + label, onclick: () => { clear(); rerender(); } }, "×")));
    const badge = $("#filters-count");
    badge.hidden = !toks.length;
    badge.textContent = toks.length;
  }

  // ---------------------------------------------------------------- popovers
  // One popover at a time. "Outside" is decided on pointerdown, before a click re-renders the
  // popover's content (a detached target would otherwise look like an outside click).
  const POP = { el: null, anchor: null, refresh: null, kind: "" };
  function openPop(el, anchor, render, kind) {
    if (POP.el === el && POP.kind === kind) { closePop(); return; }
    closePop();
    Object.assign(POP, { el, anchor, refresh: render || null, kind: kind || "" });
    if (render) render();
    el.hidden = false;
    anchor.setAttribute("aria-expanded", "true");
    placePop();
  }
  function placePop() {
    const el = POP.el, a = POP.anchor;
    if (!el || !a || !a.isConnected) return;
    const r = a.getBoundingClientRect();
    el.style.maxHeight = Math.max(160, innerHeight - r.bottom - 24) + "px";
    el.style.top = r.bottom + 8 + "px";
    el.style.left = Math.max(8, Math.min(r.right - el.offsetWidth, innerWidth - el.offsetWidth - 8)) + "px";
  }
  function closePop() {
    if (!POP.el) return;
    POP.el.hidden = true;
    if (POP.anchor) POP.anchor.setAttribute("aria-expanded", "false");
    Object.assign(POP, { el: null, anchor: null, refresh: null, kind: "" });
  }
  document.addEventListener("pointerdown", (e) => {
    if (!POP.el) return;
    if (POP.el.contains(e.target) || (POP.anchor && POP.anchor.isConnected && POP.anchor.contains(e.target))) return;
    closePop();
  }, true);
  addEventListener("resize", placePop);
  // a menu of [label, fn, class] items for a ··· button
  function openMenu(anchor, items, kind) {
    openPop($("#menu-pop"), anchor, () => {
      const pop = $("#menu-pop");
      pop.innerHTML = "";
      pop.append(h("div", { class: "menu-list" }, items.filter(Boolean).map((it) => it === "-" ? h("hr")
        : h("button", { type: "button", class: it[2] || "", disabled: !!it[3], onclick: () => { closePop(); it[1](); } }, it[0]))));
    }, kind || "menu");
  }
  function setProfile(p) {
    state.filters.profile = p; state.compare = []; state.slots.clear();
    state.explorer.config = ""; state.matrixSel = null; // their picks may not exist in another bench
    rerender();
  }

  const gb = (bytes) => (bytes ? (bytes / 1e9).toFixed(1) + " GB" : "");
  function modelInfoText(name, info) {
    if (!info) return "";
    return [name, [info.family, info.parameter_size, info.quantization, info.format].filter(Boolean).join(" · "),
      info.size_bytes ? "size " + gb(info.size_bytes) : "", info.context_length ? "context " + info.context_length.toLocaleString() + " tokens" : "",
      info.digest ? "digest " + info.digest.slice(0, 12) : ""].filter(Boolean).join("\n");
  }
  // ---------------------------------------------------------------- recommendation
  const rec = Object.assign({ maxGB: 8, maxSec: 10, minAcc: 85, cloud: false, minN: 20 }, store.get("rec", {}));
  // Until the user sets a limit, the pass-rate and time limits start from the data, so the first visit to Pick
  // names a model instead of "Nothing fits": about 10 points under the best pass rate, and the typical time of
  // the models that reach it.
  let recFromData = store.get("rec", null) == null;
  function seedRecFromData() {
    if (!recFromData) return;
    const cs = CONFIGS.filter((c) => c.stats.attempted > 0 && (rec.cloud || isLocal(c)));
    if (!cs.length) return;
    const best = Math.max(...cs.map((c) => c.stats.acc)) * 100;
    rec.minAcc = Math.max(50, Math.floor((best - 10) / 5) * 5);
    const times = cs.filter((c) => c.stats.acc * 100 >= rec.minAcc).map((c) => c.stats.avgSec).sort((a, b) => a - b);
    const typical = times.length ? times[Math.floor((times.length - 1) / 2)] : rec.maxSec;
    rec.maxSec = TIME_STOPS.find((t) => t >= typical) || TIME_STOPS[TIME_STOPS.length - 1];
  }
  let OLLAMA_SIZES = null; // installed model -> bytes, a fallback for runs without a model record
  async function loadOllamaSizes() {
    if (STATIC || OLLAMA_SIZES) return;
    OLLAMA_SIZES = {};
    try {
      const res = await api("/api/models?provider=ollama");
      for (const m of res.models || []) if (m.size) { OLLAMA_SIZES[m.id] = m.size; OLLAMA_SIZES[m.id.replace(/:latest$/, "")] = m.size; }
      state.ollama = { ok: true, n: (res.models || []).length };
    } catch (e) { state.ollama = { ok: false, n: 0 }; /* Ollama not running: sizes come from the run records only */ }
  }
  // local servers (Ollama, LM Studio, llama.cpp…) by the provider's own flag; a static report has no list
  function isLocal(c) {
    const p = c.provider || "ollama";
    const info = state.info && (state.info.providers || []).find((x) => x.name === p);
    if (info) return !!info.local || !!(c.info && c.info.size_bytes);
    return ["ollama", "lmstudio", "llamacpp"].includes(p) || !!(c.info && c.info.size_bytes);
  }
  function sizeOf(c) {
    if (c.info && c.info.size_bytes) return c.info.size_bytes;
    if ((c.provider || "ollama") === "ollama" && OLLAMA_SIZES && OLLAMA_SIZES[c.model]) return OLLAMA_SIZES[c.model];
    return null;
  }
  // The limits are sliders on fixed stops (typed values also work); dragging re-picks at once.
  const SIZE_STOPS = [0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5, 6, 7, 8, 9, 10, 12, 14, 16, 20, 24, 32, 48, 64, 96, 128, 200];
  const TIME_STOPS = [0.5, 1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10, 12, 15, 20, 25, 30, 40, 50, 60, 90, 120, 180, 300, 600];
  const nearestStop = (stops, v) => stops.reduce((bi, s, i) => (Math.abs(s - v) < Math.abs(stops[bi] - v) ? i : bi), 0);
  const recSync = []; // copy rec into the limit controls
  function renderRecommendation() { seedRecFromData(); renderRecLimits(); renderRecResult(false); }
  function renderRecLimits() {
    const lim = $("#rec-limits");
    if (lim.dataset.ready) { recSync.forEach((f) => f()); return; }
    lim.dataset.ready = "1";
    lim.innerHTML = "";
    const changed = () => { recFromData = false; store.set("rec", rec); renderRecResult(true); };
    const row = (label, key, stops, unit, min, max, step) => {
      const range = h("input", { type: "range", min: 0, max: stops ? stops.length - 1 : max, step: 1, "aria-label": label });
      const box = h("input", { type: "number", min, max, step, "aria-label": label + " (" + unit + ")" });
      const fill = () => range.style.setProperty("--fill", (range.value / range.max) * 100 + "%");
      const sync = () => { range.value = stops ? nearestStop(stops, rec[key]) : rec[key]; box.value = rec[key]; fill(); };
      range.oninput = () => { rec[key] = stops ? stops[range.value] : Number(range.value); box.value = rec[key]; fill(); changed(); };
      box.onchange = () => {
        const v = Number(box.value);
        if (!(v >= 0)) { sync(); return; }
        rec[key] = v; range.value = stops ? nearestStop(stops, v) : v; fill(); changed();
      };
      recSync.push(sync); sync();
      return h("div", { class: "lim" }, h("div", { class: "lim-head" }, h("span", null, label), h("span", { class: "lim-val" }, box, h("span", { class: "muted" }, unit))), range);
    };
    const cloud = h("input", { type: "checkbox", class: "switch", checked: rec.cloud, onchange: (e) => { rec.cloud = e.target.checked; changed(); } });
    recSync.push(() => { cloud.checked = rec.cloud; });
    lim.append(h("h2", null, "Your limits"),
      row("Model size up to", "maxGB", SIZE_STOPS, "GB", 0.5, 200, 0.5),
      row("Time per answer up to", "maxSec", TIME_STOPS, "s", 0.5, 600, 0.5),
      row("Pass rate at least", "minAcc", null, "%", 0, 100, 1),
      h("label", { class: "check small" }, cloud, "Include cloud models"));
  }
  const cfgWords = (c) => [c.mode === "on" ? "thinking on" : c.mode === "off" ? "thinking off" : "default thinking",
    c.variant === "example" ? "worked example" : "plain prompt", c.provider && c.provider !== "ollama" ? c.provider : null,
    allProfiles() ? profileLabel(c.profile) : null].filter(Boolean).join(" · ");
  function countUp(el, from, to, fmt) {
    if (from == null || from === to || reduceMotion()) { el.textContent = fmt(to); return; }
    const t0 = performance.now(), dur = 450;
    const tick = (t) => {
      const k = Math.min(1, (t - t0) / dur), e = 1 - Math.pow(1 - k, 3);
      el.textContent = fmt(from + (to - from) * e);
      if (k < 1) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  }
  // computePick: which configurations meet the limits, smallest first. Used by Pick, the Result title and Home.
  function computePick() {
    seedRecFromData();
    // at least 20 answers, or every task of a smaller bench
    const nTasks = new Set(CONFIGS.flatMap((c) => c.rows.filter((r) => !r.skipped && !r.error).map((r) => r.task_id))).size;
    const minN = Math.max(1, Math.min(rec.minN, nTasks));
    const cands = CONFIGS.filter((c) => c.stats.attempted > 0).map((c) => {
      const size = sizeOf(c), local = isLocal(c);
      const fails = [];
      if (!local && !rec.cloud) fails.push("cloud");
      if (size != null && Math.round(size / 1e8) / 10 > rec.maxGB) fails.push("too big"); // compare what is shown (one decimal)
      if (c.stats.avgSec > rec.maxSec) fails.push("too slow");
      if (c.stats.acc * 100 < rec.minAcc) fails.push("pass rate too low");
      if (c.stats.attempted < minN) fails.push(`only ${c.stats.attempted} answers`);
      return { c, size, local, fails };
    });
    const ok = cands.filter((x) => !x.fails.length)
      .sort((a, b) => (a.size ?? 1e15) - (b.size ?? 1e15) || b.c.stats.ci[0] - a.c.stats.ci[0] || a.c.stats.avgSec - b.c.stats.avgSec);
    return { minN, cands, ok };
  }
  let lastPick = null, lastAcc = null;
  function renderRecResult(live) {
    renderResultTitle();
    const body = $("#rec-body"), notes = $("#rec-notes"), tableBox = $("#pareto-table");
    body.innerHTML = ""; notes.innerHTML = ""; tableBox.innerHTML = "";
    if (state.filters.profile === "__all") {
      body.append(h("div", { class: "card hero none" }, h("div", { class: "hero-top" }, h("span", { class: "badge-none" }, "One task set at a time")),
        h("div", { class: "hero-model" }, "A pick only makes sense for one task set."),
        h("div", { class: "actions" }, MODEL.profiles.map((p) => h("button", { type: "button", onclick: () => setProfile(p) }, profileLabel(p))))));
      lastPick = null; drawPareto([], [], null, live);
      return;
    }
    const { minN, cands, ok } = computePick();
    if (!cands.length) {
      body.append(h("div", { class: "card hero none" }, h("div", { class: "hero-model" }, "No results for these filters.")));
      lastPick = null; drawPareto([], [], null, live);
      return;
    }
    const line = (x) => [h("b", null, x.c.model), ` (${cfgWords(x.c)}): `,
      h("b", null, pct(x.c.stats.acc)), ` (range ${rangeText(x.c.stats.ci)}), ${secs(x.c.stats.avgSec)} per answer`, x.size ? `, ${gb(x.size)}` : x.local ? ", size unknown" : ", cloud"];
    // what the closest model misses, in the user's own units
    const missText = (x) => x.fails.map((f) => {
      if (f === "too big") return `${gb(x.size)}, over your ${rec.maxGB} GB by ${(x.size / 1e9 - rec.maxGB).toFixed(1)} GB`;
      if (f === "too slow") return `${secs(x.c.stats.avgSec)} per answer, over your ${rec.maxSec} s by ${(x.c.stats.avgSec - rec.maxSec).toFixed(1)} s`;
      if (f === "pass rate too low") return `${Math.max(1, Math.round(rec.minAcc - x.c.stats.acc * 100))} points under your ${rec.minAcc}%`;
      if (f === "size unknown") return "its size is unknown (a run from before model records, and the model isn't installed)";
      if (f === "cloud") return "it's a cloud model (turn on Include cloud models)";
      return f;
    }).join("; ");
    const stat = (value, label, big) => h("div", { class: "hs" }, h("div", { class: "hs-val" + (big ? " big" : "") }, value), h("div", { class: "hs-lab" }, label));
    if (ok.length) {
      const best = ok[0];
      const alt = ok.slice(1).sort((a, b) => b.c.stats.ci[0] - a.c.stats.ci[0])[0];
      const changedPick = lastPick !== best.c.key;
      const accEl = stat("", "pass rate · 95% range " + rangeText(best.c.stats.ci), true);
      body.append(h("div", { class: "card hero" + (changedPick && live ? " anim" : "") },
        h("div", { class: "hero-top" }, h("span", { class: "badge-use" }, "Use"), h("span", { class: "hero-cfg" }, cfgWords(best.c))),
        h("div", { class: "hero-model" }, best.c.model),
        h("div", { class: "hero-stats" }, accEl,
          stat(secs(best.c.stats.avgSec), "per answer"),
          stat(best.size ? gb(best.size) : best.local ? "–" : "cloud", best.size ? "model size" : best.local ? "size unknown" : "no download"),
          stat(String(best.c.stats.attempted), "answers")),
        alt && alt.c.stats.ci[0] > best.c.stats.ci[1]
          ? h("p", { class: "hero-foot" }, "Clearly more accurate within your limits: ", ...line(alt), ".")
          : ok.length > 1 ? h("p", { class: "hero-foot" }, ok.length > 2
            ? `${ok.length - 1} other configurations also meet the limits; none is clearly more accurate.`
            : "1 other configuration also meets the limits; it isn't clearly more accurate.") : null));
      const acc = best.c.stats.acc * 100;
      countUp(accEl.firstChild, live && changedPick ? lastAcc : null, acc, (v) => Math.round(v) + "%");
      lastPick = best.c.key; lastAcc = acc;
    } else {
      // size is the hardware limit: prefer the most accurate configuration that fits, then say what it misses
      const hard = ["too big", "size unknown", "cloud"];
      const fits = cands.filter((x) => !x.fails.some((f) => hard.includes(f))).sort((a, b) => b.c.stats.acc - a.c.stats.acc);
      const near = fits[0] || [...cands].filter((x) => !x.fails.includes("cloud")).sort((a, b) => a.fails.length - b.fails.length || b.c.stats.acc - a.c.stats.acc)[0];
      body.append(h("div", { class: "card hero none" + (lastPick && live ? " anim" : "") },
        h("div", { class: "hero-top" }, h("span", { class: "badge-none" }, "Nothing fits")),
        h("div", { class: "hero-model" }, "No configuration meets all your limits."),
        near ? h("p", { class: "hero-foot" }, fits[0] ? `Most accurate within ${rec.maxGB} GB: ` : "Closest: ", ...line(near), " — ",
          h("span", { class: "miss" }, missText(near)), ".") : null));
      lastPick = null; lastAcc = null;
    }
    // Pareto front: nothing else is at once smaller, faster and more accurate
    // only what is under consideration: local models with a known size (cloud ones when ticked), enough answers
    const sized = cands.filter((x) => (x.local ? x.size != null : rec.cloud) && x.c.stats.attempted >= minN);
    const dominated = (x) => sized.some((y) => y !== x && (y.size ?? 0) <= (x.size ?? 0) && y.c.stats.avgSec <= x.c.stats.avgSec && y.c.stats.acc >= x.c.stats.acc &&
      ((y.size ?? 0) < (x.size ?? 0) || y.c.stats.avgSec < x.c.stats.avgSec || y.c.stats.acc > x.c.stats.acc));
    const front = sized.filter((x) => !dominated(x)).sort((a, b) => (a.size ?? 1e15) - (b.size ?? 1e15) || b.c.stats.acc - a.c.stats.acc);
    const t = h("table", { class: "grid compact rec-table" });
    t.append(h("thead", null, h("tr", null, ["Pareto front", "Size", "Pass rate", "95% range", "Avg time", "Answers", "Meets limits"].map((x) => h("th", null, x)))));
    const tb = h("tbody");
    for (const x of front) {
      tb.append(h("tr", { class: x === ok[0] ? "rec-chosen" : "" },
        h("td", null, h("b", null, x.c.model), " ", h("span", { class: "muted small" }, cfgWords(x.c))),
        h("td", { class: "num" }, x.size ? gb(x.size) : "cloud"),
        h("td", { class: "num" }, pct(x.c.stats.acc)),
        h("td", { class: "num muted" }, rangeText(x.c.stats.ci)),
        h("td", { class: "num" }, secs(x.c.stats.avgSec)),
        h("td", { class: "num" }, x.c.stats.attempted),
        h("td", { class: x.fails.length ? "bad small" : "ok" }, x.fails.length ? x.fails.join(", ") : "✓")));
    }
    t.append(tb);
    if (front.length) tableBox.append(t);
    notes.append(h("p", { class: "muted small", style: "margin:10px 0 0" }, `Local models${rec.cloud ? " and cloud" : ""} with at least ${minN} answers.` +
      (rec.cloud && sized.some((x) => !x.size) ? " Cloud models have no size, so they appear only in the table." : "")));
    if (!front.length) notes.append(h("p", { class: "muted small" }, rec.cloud
      ? `Nothing to compare: no configuration has ${minN} or more answers with a known size.`
      : `Nothing to compare: no local configuration has a known size and ${minN} or more answers. Turn on “Include cloud models” to compare cloud ones.`));
    const unknown = cands.filter((x) => x.local && x.size == null).length;
    if (unknown) notes.append(h("p", { class: "muted small" }, `${unknown} local configuration${unknown > 1 ? "s have" : " has"} no known size (runs made before model records, and the model isn't installed), so ${unknown > 1 ? "they're" : "it's"} left off the chart. ${unknown > 1 ? "They" : "It"} can still be picked.`));
    drawPareto(sized, front, ok[0] || null, live);
  }

  // the shaded box is the allowed size and pass rate; the time limit shows as hollow dots
  const limitBox = {
    id: "limitBox",
    beforeDatasetsDraw(chart) {
      const lim = chart.$limits;
      if (!lim) return;
      const { ctx, chartArea: a, scales: { x, y } } = chart;
      const x1 = Math.min(a.right, Math.max(a.left, x.getPixelForValue(lim.maxGB)));
      const y1 = Math.max(a.top, Math.min(a.bottom, y.getPixelForValue(lim.minAcc)));
      const acc = css("--accent");
      ctx.save();
      ctx.fillStyle = alpha(acc, 0.08);
      ctx.fillRect(a.left, a.top, x1 - a.left, y1 - a.top);
      ctx.strokeStyle = alpha(acc, 0.6); ctx.setLineDash([5, 4]); ctx.lineWidth = 1.25;
      ctx.beginPath(); ctx.moveTo(x1, a.top); ctx.lineTo(x1, y1); ctx.lineTo(a.left, y1); ctx.stroke();
      ctx.setLineDash([]); ctx.fillStyle = acc; ctx.font = `600 ${Chart.defaults.font.size}px ${css("--font")}`;
      ctx.fillText(`≤ ${lim.maxGB} GB · ≥ ${lim.minAcc}% · ≤ ${lim.maxSec} s`, a.left + 10, a.top + Chart.defaults.font.size + 6);
      ctx.restore();
    },
  };
  function drawPareto(sized, front, chosen, live) {
    if (!window.Chart) return;
    const plotted = sized.filter((x) => x.size); // cloud models have no size to plot
    const onFront = new Set(front.map((x) => x.c.key));
    const pt = (x) => ({ x: x.size / 1e9, y: Math.round(x.c.stats.acc * 1000) / 10, _x: x });
    const slow = (p) => p._x.c.stats.avgSec > rec.maxSec;
    const grey = css("--other"), acc = css("--accent");
    const others = plotted.filter((x) => !onFront.has(x.c.key)).map(pt);
    const frontPts = front.filter((x) => x.size).map(pt).sort((a, b) => a.x - b.x);
    const chosenPts = chosen && chosen.size ? [pt(chosen)] : [];
    const ys = plotted.map((x) => x.c.stats.acc * 100);
    const yMin = Math.max(0, Math.floor((Math.min(rec.minAcc, ...(ys.length ? ys : [50])) - 8) / 10) * 10);
    const xMax = Math.ceil(Math.max(rec.maxGB, 1, ...plotted.map((x) => x.size / 1e9)) * 1.15);
    const datasets = [
      // order: a higher number is drawn first, so the pick sits on top
      { label: "Other configurations", order: 3, data: others, pointRadius: 5, pointHoverRadius: 7, borderWidth: 1.5,
        backgroundColor: others.map((p) => (slow(p) ? "transparent" : grey)), borderColor: grey },
      { label: "Pareto front", order: 2, data: frontPts, showLine: true, borderColor: alpha(acc, 0.45), borderWidth: 1.5, borderDash: [4, 4],
        pointRadius: 6, pointHoverRadius: 8, pointBorderWidth: 1.5, pointBorderColor: acc,
        pointBackgroundColor: frontPts.map((p) => (slow(p) ? "transparent" : acc)), backgroundColor: acc },
      { label: "Your pick", order: 1, data: chosenPts, pointRadius: 11, pointHoverRadius: 13, backgroundColor: css("--good-text"), borderColor: css("--surface"), borderWidth: 3 },
    ];
    const limits = { maxGB: rec.maxGB, minAcc: rec.minAcc, maxSec: rec.maxSec };
    const ch = state.charts["chart-pareto"];
    if (live && ch && ch.canvas && ch.canvas.isConnected) {
      ch.$limits = limits;
      ch.data.datasets.forEach((d, i) => Object.assign(d, datasets[i]));
      ch.options.scales.x.max = xMax; ch.options.scales.y.min = yMin;
      ch.update();
      return;
    }
    draw("chart-pareto", {
      type: "scatter",
      data: { datasets },
      plugins: [limitBox],
      options: {
        maintainAspectRatio: false,
        scales: {
          x: { min: 0, max: xMax, title: { display: true, text: "Model size (download, GB)" }, grid: { color: css("--grid") }, ticks: { callback: (v) => v + " GB" } },
          y: { min: yMin, max: 100, title: { display: true, text: "Pass rate" }, ticks: { callback: (v) => v + "%" }, grid: { color: css("--grid") } },
        },
        plugins: {
          legend: { position: "bottom" },
          tooltip: { callbacks: { title: () => "", label: (ctx) => {
            const x = ctx.raw._x;
            return `${x.c.model} (${cfgWords(x.c)}): ${pct(x.c.stats.acc)}, ${secs(x.c.stats.avgSec)}, ${gb(x.size)}` + (x.fails.length ? ` — ${x.fails.join(", ")}` : " ✓ meets your limits");
          } } },
        },
      },
    });
    if (state.charts["chart-pareto"]) { state.charts["chart-pareto"].$limits = limits; state.charts["chart-pareto"].update("none"); }
  }

  function renderFilters() {
    const box = $("#filters");
    box.innerHTML = "";
    const f0 = state.filters;
    const all = MODEL.results.filter((r) => f0.profile === "__all" || r.profile === f0.profile);
    const present = { levels: new Set(all.map((r) => r.level)), modes: new Set(all.map((r) => r.mode)), variants: new Set(all.map((r) => r.variant)),
      cats: new Set(all.map((r) => r.category)) };
    const f = state.filters;
    const chip = (label, on, onclick, disabled, title) =>
      h("button", { class: "chip", "aria-pressed": on ? "true" : "false", onclick, disabled, title, type: "button" }, label);

    const lv = h("div", { class: "filter-group" }, h("span", { class: "filter-label" }, "Levels"),
      chip("All", f.levels.size === 0, () => { f.levels.clear(); rerender(); }),
      LEVELS.map((l) => chip("L" + l, f.levels.has(l), () => { f.levels.has(l) ? f.levels.delete(l) : f.levels.add(l); rerender(); },
        !present.levels.has(l), present.levels.has(l) ? null : "Not in the selected runs")));
    const toggleSet = (set, v) => { set.has(v) ? set.delete(v) : set.add(v); rerender(); };
    const md = h("div", { class: "filter-group" }, h("span", { class: "filter-label" }, "Thinking"),
      ["off", "on", "default"].filter((m) => present.modes.has(m)).map((m) => chip(m, f.modes.size === 0 || f.modes.has(m), () => {
        if (f.modes.size === 0) { present.modes.forEach((x) => { if (x !== m) f.modes.add(x); }); } else toggleSet(f.modes, m);
        if (f.modes.size === present.modes.size) f.modes.clear();
        rerender();
      })));
    const vr = h("div", { class: "filter-group" }, h("span", { class: "filter-label" }, "Prompt"),
      ["plain", "example"].filter((v) => present.variants.has(v)).map((v) => chip(v, f.variants.size === 0 || f.variants.has(v), () => {
        if (f.variants.size === 0) { present.variants.forEach((x) => { if (x !== v) f.variants.add(x); }); } else toggleSet(f.variants, v);
        if (f.variants.size === present.variants.size) f.variants.clear();
        rerender();
      })));
    const shownCats = CATS.filter((c) => present.cats.has(c));
    const catsAll = shownCats.every((c) => f.cats.has(c));
    const ct = h("div", { class: "filter-group" }, h("span", { class: "filter-label" }, "Categories"),
      chip("All", catsAll, () => { CATS.forEach((c) => f.cats.add(c)); rerender(); }),
      // only the task types in the selected runs; other benches' categories stay ticked in the background
      shownCats.map((c) => chip(CAT_LABEL[c], f.cats.has(c) && !catsAll, () => {
        if (catsAll) shownCats.forEach((x) => { if (x !== c) f.cats.delete(x); });
        else { f.cats.has(c) ? f.cats.delete(c) : f.cats.add(c); if (!shownCats.some((x) => f.cats.has(x))) CATS.forEach((x) => f.cats.add(x)); }
        rerender();
      })));
    const cm = h("div", { class: "filter-group" },
      chip("Common tasks only", f.common, () => { f.common = !f.common; rerender(); }, false,
        "Score every configuration on the same tasks: only tasks that all of them ran"));
    const anyLenient = MODEL.results.some((r) => r.has_lenient);
    const allLenient = MODEL.results.every((r) => r.has_lenient || r.skipped || r.error);
    const setScoring = (v) => { f.scoring = v; store.set("scoring", v); MODEL = null; rerender(); };
    const sc = h("div", { class: "filter-group" }, h("span", { class: "filter-label" }, "Scoring"),
      chip("strict", f.scoring !== "lenient", () => setScoring("strict"), false, "Exact format required, as the task asks"),
      chip("lenient", f.scoring === "lenient", () => setScoring("lenient"), !anyLenient,
        anyLenient ? (allLenient ? "Forgive format slips such as **44**, \"The answer is 44\" or JSON inside a sentence"
          : "Forgive format slips. Older runs have no lenient scores; their answers are counted strictly.")
          : "These runs were made before lenient scoring existed"),
      f.scoring === "lenient" && anyLenient && !allLenient ? h("span", { class: "muted small" }, "older runs counted strictly") : null);
    // the task set is chosen in the scope menu (setProfile)
    box.append(...[sc, lv, md, vr, ct, cm].filter(Boolean));
  }
  function rerender() { renderDashboard(); }

  function renderKpis(rows) {
    const box = $("#kpis");
    box.innerHTML = "";
    const scored = CONFIGS.filter((c) => c.stats.attempted >= 5);
    const best = scored[0];
    const fastGood = [...scored].filter((c) => best && c.stats.acc >= best.stats.acc - 0.1)
      .sort((a, b) => a.stats.avgSec - b.stats.avgSec)[0];
    const fastest = [...scored].filter((c) => c.stats.tps).sort((a, b) => b.stats.tps - a.stats.tps)[0];
    const att = rows.filter((r) => !r.skipped && !r.error);
    const errs = rows.filter((r) => !r.skipped && r.error).length;
    const passRate = att.length ? att.filter((r) => r.pass).length / att.length : null;
    const tile = (label, value, foot) => h("div", { class: "kpi" }, h("div", { class: "k-label" }, label),
      h("div", { class: "k-value" }, value), h("div", { class: "k-foot", title: foot || "" }, foot || " "));
    box.append(
      tile("Answers analysed", att.length.toLocaleString(), `${CONFIGS.length} configurations · ${MODEL.runs.length} run${MODEL.runs.length === 1 ? "" : "s"}` +
        (errs ? ` · ${errs} errors not counted` : "")),
      tile("Best accuracy", best ? pct(best.stats.acc) : "–", best ? `${cfgLabel(best, true)} · range ${rangeText(best.stats.ci)}` : ""),
      tile("Fast and nearly as good", fastGood ? secs(fastGood.stats.avgSec) : "–",
        fastGood ? `${cfgLabel(fastGood, true)} · ${pct(fastGood.stats.acc)}` : ""),
      tile("Fastest generation", fastest ? num(fastest.stats.tps, 0) + " tok/s" : "–", fastest ? cfgLabel(fastest, true) : ""),
      tile("Overall pass rate", pct(passRate), "all configurations, filtered tasks"),
    );
  }

  const COLS = [
    { key: "name", label: "Configuration", sort: (c) => c.model + c.mode + c.variant },
    { key: "acc", label: "Pass rate", sort: (c) => c.stats.acc ?? -1 },
    { key: "passed", label: "Passed", num: true, sort: (c) => c.stats.passed },
    { key: "levels", label: "Levels", sort: (c) => c.stats.levels.length },
    { key: "avg", label: "Avg time", num: true, sort: (c) => c.stats.avgSec ?? 1e9 },
    { key: "med", label: "Median", num: true, sort: (c) => c.stats.medSec ?? 1e9 },
    { key: "tok", label: "Avg tokens", num: true, sort: (c) => c.stats.avgTok ?? 1e9 },
    { key: "tps", label: "Tok/s", num: true, sort: (c) => c.stats.tps ?? -1 },
    { key: "err", label: "Errors", num: true, sort: (c) => c.stats.errors, title: "Requests that failed (rate limit, timeout, not sent). Not counted in the pass rate." },
    { key: "cap", label: "Cut off", num: true, sort: (c) => c.stats.capHits, title: "Answers cut off by the token cap. Not counted in the pass rate: raise max tokens and re-run." },
    { key: "fmt", label: "Format", num: true, sort: (c) => c.stats.format ?? -1,
      title: "Of the answers that were right once format slips are forgiven, the share that also followed the requested format exactly. Runs made before lenient scoring show –." },
  ];
  function levelSpan(ls) {
    if (!ls.length) return "–";
    const parts = []; let a = ls[0], b = ls[0];
    for (const l of ls.slice(1).concat([null])) {
      if (l === b + 1) { b = l; continue; }
      parts.push(a === b ? "L" + a : `L${a}–${b}`); a = b = l;
    }
    return parts.join(", ");
  }
  // five columns by default; the Columns menu adds the rest (Stage mode always shows the five)
  const LB_DEFAULT = ["name", "acc", "passed", "avg", "err"];
  let lbCols = new Set(store.get("lbCols", LB_DEFAULT));
  // Cut off joins the defaults whenever answers were cut off: they are missing from the pass rate, so say how many
  const visibleCols = () => COLS.filter((c) => c.key === "name" || c.key === "acc" || (state.stage ? LB_DEFAULT.includes(c.key) : lbCols.has(c.key)) ||
    (c.key === "cap" && CONFIGS.some((x) => x.stats.capHits)));
  function renderColsMenu() {
    const pop = $("#menu-pop");
    pop.innerHTML = "";
    pop.append(h("div", { class: "pop-title" }, "Columns"),
      h("div", { class: "pop-list" }, COLS.filter((c) => c.key !== "name" && c.key !== "acc").map((c) => h("label", { class: "pop-item", title: c.title || null },
        h("input", { type: "checkbox", checked: lbCols.has(c.key), onchange: (e) => {
          e.target.checked ? lbCols.add(c.key) : lbCols.delete(c.key);
          store.set("lbCols", [...lbCols]); renderLeaderboard();
        } }), h("span", { class: "grow" }, c.label)))),
      h("div", { class: "actions", style: "margin-top:8px" }, h("button", { type: "button", class: "btn-quiet", onclick: () => {
        lbCols = new Set(LB_DEFAULT); store.set("lbCols", LB_DEFAULT); renderColsMenu(); renderLeaderboard();
      } }, "Reset to five"), state.stage ? h("span", { class: "muted small" }, "Stage mode shows the five") : null));
  }
  function renderLeaderboard() {
    const t = $("#leaderboard");
    t.innerHTML = "";
    const cols = visibleCols();
    const col = COLS.find((c) => c.key === state.sort.key) || COLS[1];
    const list = [...CONFIGS].sort((a, b) => {
      const x = col.sort(a), y = col.sort(b);
      const d = typeof x === "string" ? x.localeCompare(y) : x - y;
      return state.sort.asc ? d : -d;
    });
    const head = h("tr", null, cols.map((c) => h("th", {
      title: c.title || null,
      class: ["sortable", c.num ? "num" : "", state.sort.key === c.key ? "sorted" : "", state.sort.key === c.key && state.sort.asc ? "asc" : ""].join(" "),
      onclick: () => { state.sort = { key: c.key, asc: state.sort.key === c.key ? !state.sort.asc : c.key === "name" || c.key === "avg" || c.key === "med" || c.key === "tok" || c.key === "err" || c.key === "cap" }; renderLeaderboard(); },
    }, c.label)));
    // the leader is the configuration with the highest *low end* of its range, so 97 of 100 beats a lucky
    // 10 of 10; others whose range reaches the leader's are statistically tied with it
    const best = [...CONFIGS].filter((c) => c.stats.ci).sort((a, b) => b.stats.ci[0] - a.stats.ci[0])[0];
    const tied = (c) => best && c !== best && c.stats.ci && c.stats.ci[1] >= best.stats.ci[0];
    const nTied = CONFIGS.filter(tied).length;
    const note = $("#lb-note");
    note.hidden = !best || CONFIGS.length < 2;
    note.innerHTML = "";
    if (best && CONFIGS.length > 1) {
      note.append(nTied
        ? h("span", null, "Most reliably best: ", h("b", null, cfgLabel(best, true)), ` (${pct(best.stats.acc)}, 95% range ${rangeText(best.stats.ci)}). `,
          h("b", null, "Too close to call: "), `${nTied} other configuration${nTied === 1 ? "" : "s"} marked ≈ could be just as good. More tasks or repetitions would separate them.`)
        : h("span", null, h("b", null, cfgLabel(best, true)), ` leads clearly: its 95% range (${rangeText(best.stats.ci)}) doesn't overlap any other.`));
    }
    const body = h("tbody");
    for (const c of list) {
      const s = c.stats, on = state.compare.includes(c.key);
      const sw = h("span", { class: "swatch" + (on ? "" : " none"), style: on ? `background:${colorOf(c.key)}` : "" });
      const cell = {
        name: () => h("td", { title: modelInfoText(c.model, c.info) || null }, sw, h("b", null, c.model),
          c.info ? h("span", { class: "model-build" }, [c.info.parameter_size, c.info.quantization, gb(c.info.size_bytes)].filter(Boolean).join(" · ")) : null,
          h("span", { class: "tag" }, c.mode === "on" ? "thinking" : c.mode === "off" ? "no thinking" : "default"),
          h("span", { class: "tag" }, c.variant),
          c.provider !== "ollama" ? h("span", { class: "tag" }, c.provider) : null,
          allProfiles() ? h("span", { class: "tag tag-profile" }, profileLabel(c.profile)) : null),
        acc: () => h("td", { title: s.ci ? `95% range: ${rangeText(s.ci)} (${s.passed} of ${s.attempted})` : null },
          h("div", { class: "bar-cell" },
            h("div", { class: "bar-track" },
              h("div", { class: "bar-fill", style: `width:${(s.acc || 0) * 100}%` }),
              s.ci ? h("div", { class: "bar-ci", style: `left:${s.ci[0] * 100}%;width:${(s.ci[1] - s.ci[0]) * 100}%` }) : null),
            h("b", null, pct(s.acc)),
            h("span", { class: "ci-text" }, rangeText(s.ci)),
            c === best && nTied ? h("span", { class: "tag tag-top" }, "top") : null,
            tied(c) ? h("span", { class: "tag tag-tie", title: "Its range overlaps the top configuration's: it may be just as good" }, "≈ top") : null)),
        passed: () => h("td", { class: "num" }, `${s.passed}/${s.attempted}`),
        levels: () => h("td", null, levelSpan(s.levels)),
        avg: () => h("td", { class: "num" }, secs(s.avgSec)),
        med: () => h("td", { class: "num" }, secs(s.medSec)),
        tok: () => h("td", { class: "num" }, num(s.avgTok)),
        tps: () => h("td", { class: "num", title: s.sources.has("wall") ? "includes end-to-end estimates (network or a server-reported time that was impossible)" : "" },
          num(s.tps, 1) + (s.sources.has("wall") ? "*" : "")),
        err: () => h("td", { class: "num" + (s.errors ? " bad" : "") }, s.errors),
        cap: () => h("td", { class: "num" + (s.capHits ? " bad" : "") }, s.capHits),
        fmt: () => h("td", { class: "num" + (s.format != null && s.format < 0.8 ? " bad" : ""),
          title: s.format != null ? `${s.fmtOk} of ${s.lenOk} right answers followed the format exactly` : "no lenient scores in these runs" }, s.format != null ? pct(s.format) : "–"),
      };
      const tr = h("tr", { class: "selectable", onclick: () => toggleCompare(c.key), title: on ? "Remove from comparison" : "Add to comparison" },
        cols.map((x) => cell[x.key]()));
      body.append(tr);
    }
    t.append(h("thead", null, head), body);
  }

  function renderCompareChips() {
    const box = $("#compare-chips");
    box.innerHTML = "";
    box.append(h("span", { class: "strip-label" }, "Comparing"));
    for (const k of state.compare) {
      const c = CONFIGS.find((x) => x.key === k);
      if (!c) continue;
      box.append(h("span", { class: "compare-chip" },
        h("span", { class: "swatch", style: `background:${colorOf(k)}` }), cfgLabel(c, true),
        h("button", { type: "button", title: "Remove", "aria-label": "Remove " + cfgLabel(c, true), onclick: () => toggleCompare(k) }, "×")));
    }
    const add = h("button", { type: "button", class: "compare-chip compare-add", "aria-haspopup": "true", "aria-expanded": POP.kind === "compare" ? "true" : "false",
      onclick: (e) => openPop($("#menu-pop"), e.currentTarget, renderCompareMenu, "compare") }, state.compare.length >= MAX_COMPARE ? "Change…" : "+ Add");
    box.append(add);
    if (POP.kind === "compare") POP.anchor = add; // the strip was redrawn under an open menu
  }
  function renderCompareMenu() {
    const pop = $("#menu-pop");
    pop.innerHTML = "";
    pop.append(h("div", { class: "pop-title" }, `Compare up to ${MAX_COMPARE}`),
      h("div", { class: "pop-list" }, CONFIGS.map((c) => {
        const on = state.compare.includes(c.key);
        return h("label", { class: "pop-item" },
          h("input", { type: "checkbox", checked: on, onchange: () => toggleCompare(c.key) }),
          h("span", { class: "swatch" + (on ? "" : " none"), style: on ? `background:${colorOf(c.key)}` : "" }),
          h("span", { class: "grow" }, cfgLabel(c, true)), h("span", { class: "muted small" }, pct(c.stats.acc)));
      })));
  }

  const compared = () => state.compare.map((k) => CONFIGS.find((c) => c.key === k)).filter(Boolean);

  function renderRadar() {
    // only task types the compared configurations ran: CATS merges every bench's categories
    const list = compared();
    const cats = CATS.filter((c) => state.filters.cats.has(c) && list.some((x) => x.stats.byCat[c]));
    const datasets = list.map((c) => {
      const col = colorOf(c.key);
      return {
        label: cfgLabel(c, true),
        data: cats.map((k) => { const v = c.stats.byCat[k]; return v ? Math.round((v.p / v.n) * 100) : null; }),
        borderColor: col, backgroundColor: alpha(col, 0.08), borderWidth: 2,
        pointBackgroundColor: col, pointBorderColor: css("--surface"), pointBorderWidth: 2, pointRadius: 4, pointHoverRadius: 6,
        _cfg: c,
      };
    });
    const box = $("#chart-radar").parentElement;
    let msg = box.querySelector(".chart-msg");
    if (!cats.length) {
      // nothing to draw: say why instead of an empty frame
      if (state.charts["chart-radar"]) { state.charts["chart-radar"].destroy(); delete state.charts["chart-radar"]; }
      if (!msg) box.append(msg = h("div", { class: "chart-msg muted" }));
      msg.textContent = list.length ? "The compared configurations answered none of the task types in view. Widen Categories or Levels in View options."
        : "Pick configurations to compare (the chips above) to see their strengths.";
      return;
    }
    if (msg) msg.remove();
    const tip = (ctx) => {
      const c = ctx.dataset._cfg, cat = cats[ctx.dataIndex], v = c.stats.byCat[cat];
      return v ? `${ctx.dataset.label}: ${Math.round((v.p / v.n) * 100)}% (${v.p}/${v.n})` : `${ctx.dataset.label}: not run`;
    };
    if (cats.length < 3) {
      // a radar needs three axes: with one or two task types it collapses to a dot or a line, so use bars
      draw("chart-radar", {
        type: "bar",
        data: { labels: cats.map((c) => CAT_LABEL[c]), datasets: datasets.map((d) => Object.assign({}, d, { backgroundColor: d.borderColor, borderWidth: 0, borderRadius: 4, maxBarThickness: 48 })) },
        options: {
          maintainAspectRatio: false,
          scales: { y: { min: 0, max: 100, ticks: { stepSize: 25, callback: (v) => v + "%" }, grid: { color: css("--grid") } }, x: { grid: { display: false } } },
          plugins: { legend: { position: "bottom" }, tooltip: { callbacks: { label: tip } } },
        },
      });
      return;
    }
    draw("chart-radar", {
      type: "radar",
      data: { labels: cats.map((c) => CAT_LABEL[c]), datasets },
      options: {
        maintainAspectRatio: false,
        scales: { r: { min: 0, max: 100, ticks: { stepSize: 25, backdropColor: "transparent", color: css("--muted"), callback: (v) => (v === 100 ? "" : v + "%") },
          grid: { color: css("--grid") }, angleLines: { color: css("--grid") }, pointLabels: { color: css("--ink-2"), font: { size: Chart.defaults.font.size } } } },
        plugins: {
          legend: { position: "bottom" },
          tooltip: { callbacks: { label: tip } },
        },
      },
    });
  }

  function renderLevels() {
    const present = new Set(CONFIGS.flatMap((c) => c.stats.levels));
    const levels = LEVELS.filter((l) => present.has(l));
    const datasets = compared().map((c) => {
      const col = colorOf(c.key);
      return {
        label: cfgLabel(c, true), _cfg: c,
        data: levels.map((l) => { const v = c.stats.byLevel[l]; return v ? Math.round((v.p / v.n) * 100) : null; }),
        borderColor: col, backgroundColor: col, borderWidth: 2, tension: 0.25, spanGaps: false,
        pointRadius: 4, pointHoverRadius: 6, pointBorderColor: css("--surface"), pointBorderWidth: 2,
      };
    });
    draw("chart-levels", {
      type: "line",
      data: { labels: levels.map((l) => "L" + l), datasets },
      options: {
        maintainAspectRatio: false, interaction: { mode: "index", intersect: false },
        scales: {
          y: { min: 0, max: 100, ticks: { callback: (v) => v + "%" }, grid: { color: css("--grid") } },
          x: { grid: { display: false } },
        },
        plugins: { legend: { position: "bottom" }, tooltip: { callbacks: { label: (ctx) => {
          const v = ctx.dataset._cfg.stats.byLevel[levels[ctx.dataIndex]];
          return v ? `${ctx.dataset.label}: ${Math.round((v.p / v.n) * 100)}% (${v.p}/${v.n})` : `${ctx.dataset.label}: not run`;
        } } } },
      },
    });
  }

  function renderScatter() {
    const pts = CONFIGS.filter((c) => c.stats.avgSec > 0);
    const other = pts.filter((c) => !state.compare.includes(c.key));
    const sets = [];
    if (other.length) sets.push({
      label: "Other configurations", data: other.map((c) => ({ x: c.stats.avgSec, y: Math.round(c.stats.acc * 100), _cfg: c })),
      backgroundColor: css("--other"), borderColor: css("--surface"), borderWidth: 2, pointRadius: 5, pointHoverRadius: 7,
    });
    for (const c of compared()) {
      if (!(c.stats.avgSec > 0)) continue;
      sets.push({ label: cfgLabel(c, true), data: [{ x: c.stats.avgSec, y: Math.round(c.stats.acc * 100), _cfg: c }],
        backgroundColor: colorOf(c.key), borderColor: css("--surface"), borderWidth: 2, pointRadius: 7, pointHoverRadius: 9 });
    }
    draw("chart-scatter", {
      type: "scatter",
      data: { datasets: sets },
      options: {
        maintainAspectRatio: false,
        scales: {
          x: { type: "logarithmic", title: { display: true, text: "Average time per answer (s, log scale)" }, grid: { color: css("--grid") },
            ticks: { callback: (v) => ([0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50, 100, 200, 500].includes(Number(v)) ? v + "s" : "") } },
          y: { min: 0, max: 100, title: { display: true, text: "Pass rate" }, ticks: { callback: (v) => v + "%" }, grid: { color: css("--grid") } },
        },
        plugins: { legend: { position: "bottom" }, tooltip: { callbacks: {
          title: () => "",
          label: (ctx) => { const c = ctx.raw._cfg; return `${cfgLabel(c, true)}: ${pct(c.stats.acc)} in ${secs(c.stats.avgSec)}`; },
        } } },
        onClick: (_e, els, chart) => { if (els[0]) toggleCompare(chart.data.datasets[els[0].datasetIndex].data[els[0].index]._cfg.key); },
      },
    });
  }

  function renderSpeed() {
    const list = CONFIGS.filter((c) => c.stats.tps > 0).sort((a, b) => b.stats.tps - a.stats.tps);
    const box = $("#speed-box");
    box.style.height = Math.max(240, 28 * list.length + 60) + "px";
    const anyWall = list.some((c) => c.stats.sources.has("wall"));
    $("#tps-note").textContent = anyWall ? "* marks configurations where some times are end-to-end (network included, or the server reported an impossible time)." : "";
    draw("chart-speed", {
      type: "bar",
      data: {
        labels: list.map((c) => cfgLabel(c, true) + (c.stats.sources.has("wall") ? " *" : "")),
        datasets: [{ label: "Tokens per second", data: list.map((c) => Number(c.stats.tps.toFixed(1))),
          backgroundColor: list.map((c) => (state.compare.includes(c.key) ? colorOf(c.key) : css("--other"))),
          borderRadius: 4, borderSkipped: "start", barThickness: 14, _list: list }],
      },
      options: {
        indexAxis: "y", maintainAspectRatio: false,
        scales: { x: { title: { display: true, text: "tokens / second" }, grid: { color: css("--grid") } }, y: { grid: { display: false } } },
        plugins: { legend: { display: false }, tooltip: { callbacks: { label: (ctx) => {
          const c = list[ctx.dataIndex];
          return `${num(c.stats.tps, 1)} tok/s · avg ${num(c.stats.avgTok)} tokens · ${secs(c.stats.avgSec)} per answer`;
        } } } },
        onClick: (_e, els) => { if (els[0]) toggleCompare(list[els[0].index].key); },
      },
    });
  }

  // sequential ramp: 0..1 -> step index 0..7
  function seqStep(v) { return v == null ? null : Math.min(7, Math.round(v * 7)); }
  function seqStyle(v) {
    const s = seqStep(v);
    if (s == null) return "";
    const dark = document.documentElement.dataset.themeResolved === "dark";
    const ink = dark ? (s >= 5 ? "#0b0b0b" : "#f0efec") : (s >= 4 ? "#ffffff" : "#0b0b0b");
    return `background:var(--seq-${s});color:${ink}`;
  }
  function seqLegend(lo, hi) {
    return h("div", { class: "legend" }, lo, h("span", { class: "ramp" }, [0, 1, 2, 3, 4, 5, 6, 7].map((i) => h("span", { style: `background:var(--seq-${i})` }))), hi);
  }

  function renderCatHeat() {
    const box = $("#heat-cat");
    box.innerHTML = "";
    // only categories some configuration answered (merged benches bring categories no shown run has)
    const cats = CATS.filter((c) => state.filters.cats.has(c) && CONFIGS.some((x) => x.stats.byCat[c]));
    const t = h("table", { class: "heat" });
    t.append(h("thead", null, h("tr", null, h("th"), cats.map((c) => h("th", null, CAT_LABEL[c])), h("th", null, "All"))));
    const tb = h("tbody");
    for (const c of CONFIGS) {
      const tr = h("tr", null, h("th", null,
        state.compare.includes(c.key) ? h("span", { class: "swatch", style: `background:${colorOf(c.key)}` }) : h("span", { class: "swatch none" }),
        cfgLabel(c, true)));
      for (const k of [...cats, "__all"]) {
        const v = k === "__all" ? { p: c.stats.passed, n: c.stats.attempted } : c.stats.byCat[k];
        if (!v) { tr.append(h("td", { class: "empty-cell" }, "–")); continue; }
        const rate = v.p / v.n;
        const td = h("td", { style: seqStyle(rate) }, Math.round(rate * 100));
        attachTip(td, `<b>${esc(cfgLabel(c, true))}</b><br>${esc(k === "__all" ? "All categories" : CAT_LABEL[k])}: ${Math.round(rate * 100)}% <span class="t-sub">(${v.p}/${v.n})</span>`);
        tr.append(td);
      }
      tb.append(tr);
    }
    t.append(tb);
    box.append(t, seqLegend("0%", "100% pass rate"));
  }

  // errorKind groups request errors for display.
  function errorKind(e) {
    return /token cap/.test(e) ? "cut off by the token cap" : /^not run/.test(e) ? "not sent: model stayed busy" : /rate-limited upstream|rate-limited by its provider/.test(e) ? "rate-limited by the model's provider"
      : /daily request limit/.test(e) ? "daily limit reached" : /status 429|Rate limit/i.test(e) ? "rate limit"
      : /timeout/.test(e) ? "timeout" : /status 5\d\d|Provider returned error/.test(e) ? "provider error" : "request error";
  }
  const BUSY_HINT = "Free OpenRouter models are shared by everyone, so the company hosting a model sometimes refuses requests for a while. " +
    "This is not your account limit and those requests are not scored. Resume the run later to fill the gaps, choose a less busy free model, " +
    "or add your own key for that provider under OpenRouter → Settings → Integrations.";

  function renderFocus() {
    const sel = $("#focus-select");
    sel.innerHTML = "";
    // the compared configurations first: one selection model for the whole app
    const opt = (c) => h("option", { value: c.key, selected: c.key === state.focus }, cfgLabel(c, true));
    const comp = compared(), rest = CONFIGS.filter((c) => !state.compare.includes(c.key));
    if (comp.length) sel.append(h("optgroup", { label: "Compared" }, comp.map(opt)));
    if (rest.length) sel.append(h("optgroup", { label: comp.length ? "Others" : "All configurations" }, rest.map(opt)));
    sel.onchange = () => { state.focus = sel.value; renderFocus(); };
    const c = CONFIGS.find((x) => x.key === state.focus);
    const box = $("#heat-catlevel"), rb = $("#fail-reasons");
    box.innerHTML = ""; rb.innerHTML = "";
    if (!c) return;
    box.append(focusHeat(c));
    rb.append(failReasons(c));
  }
  // one configuration by category and level
  function focusHeat(c) {
    const wrap = h("div");
    const levels = LEVELS.filter((l) => c.stats.byLevel[l]);
    const cats = CATS.filter((k) => state.filters.cats.has(k) && c.stats.byCat[k]);
    const cell = {};
    for (const r of c.rows) {
      if (r.skipped) continue;
      const k = r.category + "|" + r.level;
      const v = (cell[k] = cell[k] || { p: 0, n: 0, ex: [] });
      v.n++; if (r.pass && !r.error) v.p++;
      if (v.ex.length < 2) v.ex.push(r);
    }
    const t = h("table", { class: "heat" });
    t.append(h("thead", null, h("tr", null, h("th"), levels.map((l) => h("th", null, "L" + l)))));
    const tb = h("tbody");
    for (const k of cats) {
      const tr = h("tr", null, h("th", null, CAT_LABEL[k]));
      for (const l of levels) {
        const v = cell[k + "|" + l];
        if (!v) { tr.append(h("td", { class: "empty-cell" }, "–")); continue; }
        const rate = v.p / v.n;
        const td = h("td", { style: seqStyle(rate) }, v.n > 1 ? Math.round(rate * 100) + "%" : v.p ? "✓" : "✗");
        const ex = v.ex[0];
        attachTip(td, () => `<b>${esc(CAT_LABEL[k])} · L${l}</b> — ${v.p}/${v.n} passed<br>` +
          `<span class="t-sub">${esc(ex.task_id)}</span><br>Answer: ${esc((ex.error || ex.response || "(empty)").slice(0, 120))}` +
          (ex.reason ? `<br><span class="t-sub">${esc(ex.reason)}</span>` : ""));
        tr.append(td);
      }
      tb.append(tr);
    }
    t.append(tb);
    wrap.append(h("div", { class: "table-wrap" }, t), seqLegend("failed", "passed"));
    return wrap;
  }
  // why one configuration fails, and which requests ended in errors
  function failReasons(c) {
    const rb = h("div");
    const reasons = new Map(), errors = new Map();
    for (const r of c.rows) {
      if (r.skipped || (r.pass && !r.error)) continue;
      if (r.error) { const k = errorKind(r.error); errors.set(k, (errors.get(k) || 0) + 1); continue; }
      let why = r.reason || "wrong answer";
      why = /token cap/.test(why) ? "hit the token cap" : /^want /.test(why) ? "wrong value" : /pattern did not match/.test(why) ? "wrong format / order"
        : /words, want/.test(why) ? "wrong word count" : /not a JSON/.test(why) ? "not valid JSON" : /key ".*" is/.test(why) ? "wrong JSON value"
        : /missing key/.test(why) ? "missing JSON key" : /empty answer/.test(why) ? "empty answer" : /missing a required word/.test(why) ? "missing a required word" : why;
      reasons.set(why, (reasons.get(why) || 0) + 1);
    }
    if (errors.size) {
      const n = [...errors.values()].reduce((a, b) => a + b, 0);
      rb.append(h("p", { class: "sub" }, `${n} request${n === 1 ? "" : "s"} ended in an error and ${n === 1 ? "is" : "are"} not counted as wrong answers:`));
      for (const [kind, k] of [...errors.entries()].sort((a, b) => b[1] - a[1])) rb.append(h("div", { class: "reason-row" }, h("span", null, kind), h("span"), h("span", { class: "num" }, k)));
      rb.append(h("hr", { style: "border:0;border-top:1px solid var(--grid);margin:10px 0" }));
    }
    const total = [...reasons.values()].reduce((a, b) => a + b, 0);
    if (!total) { rb.append(h("p", { class: "muted" }, "No wrong answers in the filtered tasks.")); return rb; }
    const byCat = CATS.map((k) => ({ k, v: c.stats.byCat[k] })).filter((x) => x.v && x.v.p < x.v.n).sort((a, b) => (b.v.n - b.v.p) - (a.v.n - a.v.p));
    rb.append(h("p", { class: "sub" }, `${total} failed answer${total === 1 ? "" : "s"} out of ${c.stats.attempted}.`));
    for (const [why, n] of [...reasons.entries()].sort((a, b) => b[1] - a[1])) {
      rb.append(h("div", { class: "reason-row" }, h("span", null, why),
        h("div", { class: "bar-track" }, h("div", { class: "bar-fill", style: `width:${(n / total) * 100}%` })), h("span", { class: "num" }, n)));
    }
    if (byCat.length) rb.append(h("p", { class: "sub", style: "margin-top:12px" }, "Most failures: " +
      byCat.slice(0, 3).map((x) => `${CAT_LABEL[x.k]} (${x.v.n - x.v.p})`).join(", ") + "."));
    return rb;
  }

  // diverging delta: -1..1 -> style
  function divStyle(d) {
    if (d == null) return "";
    const a = Math.abs(d), step = a < 0.05 ? 0 : a < 0.15 ? 1 : a < 0.3 ? 2 : a < 0.5 ? 3 : 4;
    if (step === 0) return "background:var(--mid);color:var(--ink-2)";
    const dark = document.documentElement.dataset.themeResolved === "dark";
    const ink = step >= 3 ? (dark ? "#0b0b0b" : "#ffffff") : "var(--ink)";
    return `background:var(--${d > 0 ? "pos" : "neg"}-${step});color:${ink}`;
  }
  function effectTable(rows, field, a, b, title, labelA, labelB) {
    // pair configs that differ only in `field`
    const groups = new Map();
    for (const r of rows) {
      if (r.skipped) continue;
      const v = r[field];
      if (v !== a && v !== b) continue;
      const gk = [r.provider, r.model, field === "mode" ? r.variant : r.mode].join("|");
      if (!groups.has(gk)) groups.set(gk, { model: r.model, other: field === "mode" ? r.variant : r.mode, a: new Map(), b: new Map() });
      const g = groups.get(gk);
      const side = v === a ? g.a : g.b;
      const tk = r.task_id + "#" + r.run;
      side.set(tk, r);
    }
    const cats = CATS.filter((c) => state.filters.cats.has(c) && rows.some((r) => r.category === c));
    const wrap = h("div", null, h("h3", null, title));
    const t = h("table", { class: "heat" });
    t.append(h("thead", null, h("tr", null, h("th"), cats.map((c) => h("th", null, CAT_LABEL[c].split(" ")[0])), h("th", null, "All"), h("th", null, "Time ×"))));
    const tb = h("tbody");
    let any = false;
    for (const g of groups.values()) {
      const common = [...g.a.keys()].filter((k) => g.b.has(k) && !g.a.get(k).error && !g.b.get(k).error);
      if (common.length < 3) continue;
      any = true;
      const agg = (filter) => {
        let pa = 0, pb = 0, n = 0, ta = 0, tb2 = 0;
        for (const k of common) {
          const ra = g.a.get(k), rb = g.b.get(k);
          if (filter && ra.category !== filter) continue;
          if (ra.error || rb.error) continue; // only tasks both settings actually answered
          n++; if (ra.pass) pa++; if (rb.pass) pb++;
          ta += ra.seconds || 0; tb2 += rb.seconds || 0;
        }
        return { n, d: n ? (pb - pa) / n : null, pa, pb, ta, tb: tb2 };
      };
      const label = `${g.model} · ${g.other}`;
      const tr = h("tr", null, h("th", null, label));
      for (const c of [...cats, null]) {
        const v = agg(c);
        if (!v.n) { tr.append(h("td", { class: "empty-cell" }, "–")); continue; }
        const pts = Math.round(v.d * 100);
        const td = h("td", { style: divStyle(v.d) }, (pts > 0 ? "+" : "") + pts);
        attachTip(td, `<b>${esc(label)}</b> · ${esc(c ? CAT_LABEL[c] : "All categories")}<br>${esc(labelA)}: ${v.pa}/${v.n} · ${esc(labelB)}: ${v.pb}/${v.n}<br>` +
          `<span class="t-sub">${pts > 0 ? "+" : ""}${pts} points</span>`);
        tr.append(td);
      }
      const all = agg(null);
      tr.append(h("td", { class: "mono", style: "min-width:56px" }, all.ta > 0 ? (all.tb / all.ta).toFixed(1) + "×" : "–"));
      tb.append(tr);
    }
    t.append(tb);
    if (!any) { wrap.append(h("p", { class: "muted" }, `No model was run both ${labelA} and ${labelB} on the same tasks.`)); return wrap; }
    wrap.append(h("div", { class: "table-wrap" }, t));
    return wrap;
  }
  function renderEffects(rows) {
    const box = $("#effects");
    box.innerHTML = "";
    box.append(effectTable(rows, "mode", "off", "on", "Thinking on vs. off", "off", "on"),
      effectTable(rows, "variant", "plain", "example", "Worked example vs. plain prompt", "plain", "example"));
    box.append(h("div", { class: "legend", style: "grid-column:1/-1" }, "worse",
      h("span", { class: "ramp" }, [4, 3, 2, 1].map((i) => h("span", { style: `background:var(--neg-${i})` })), h("span", { style: "background:var(--mid)" }),
        [1, 2, 3, 4].map((i) => h("span", { style: `background:var(--pos-${i})` }))), "better · Time × = how many times slower (or faster, below 1)"));
  }

  function renderMatrix(rows) {
    const box = $("#task-matrix");
    box.innerHTML = "";
    const taskIds = [...new Set(rows.filter((r) => !r.skipped).map((r) => r.task_id))];
    const info = (id) => MODEL.tasks.get(id) || { id, level: 0, category: "" };
    taskIds.sort((a, b) => info(a).level - info(b).level || CATS.indexOf(info(a).category) - CATS.indexOf(info(b).category));
    const byLevel = new Map();
    for (const id of taskIds) { const l = info(id).level; if (!byLevel.has(l)) byLevel.set(l, []); byLevel.get(l).push(id); }
    const cellRows = new Map(); // cfg|task -> rows
    for (const r of rows) {
      if (r.skipped) continue;
      const k = cfgKey(r) + "§" + r.task_id;
      if (!cellRows.has(k)) cellRows.set(k, []);
      cellRows.get(k).push(r);
    }
    const t = h("table", { class: "matrix" });
    const head = h("tr", null, h("th"));
    [...byLevel.entries()].forEach(([l, ids], i) => {
      if (i) head.append(h("th"));
      head.append(h("th", { class: "lvl", colspan: ids.length }, "L" + l));
    });
    t.append(h("thead", null, head));
    const tb = h("tbody");
    for (const c of CONFIGS) {
      const tr = h("tr", null, h("th", { class: "rowh" },
        state.compare.includes(c.key) ? h("span", { class: "swatch", style: `background:${colorOf(c.key)}` }) : h("span", { class: "swatch none" }),
        cfgLabel(c, true)));
      [...byLevel.values()].forEach((ids, i) => {
        if (i) tr.append(h("td", { class: "gap" }));
        for (const id of ids) {
          const rs = cellRows.get(c.key + "§" + id);
          if (!rs) { tr.append(h("td", { class: "na" })); continue; }
          const ok = rs.filter((r) => r.pass && !r.error).length, errs = rs.filter((r) => r.error).length;
          const cls = errs === rs.length ? "err" : "";
          const sel = state.matrixSel && state.matrixSel.task === id ? " sel" : "";
          const td = h("td", { class: cls + sel, "data-task": id, style: cls ? "" : `background:var(--seq-${ok === rs.length ? 6 : ok ? 3 : 1})`,
            onclick: () => openQuickLook(id) });
          const ti = info(id);
          attachTip(td, () => `<b>${esc(id)}</b> · ${esc(CAT_LABEL[ti.category] || ti.category)} · L${ti.level}<br>${esc(cfgLabel(c, true))}<br>` +
            `${ok}/${rs.length} passed${errs ? `, ${errs} error${errs > 1 ? "s" : ""}` : ""}<br>Answer: ${esc((rs[0].error || rs[0].response || "(empty)").slice(0, 100))}`);
          tr.append(td);
        }
      });
      tb.append(tr);
    }
    t.append(tb);
    box.append(t, h("div", { class: "legend" },
      h("span", { class: "ramp" }, h("span", { style: "background:var(--seq-6)" })), "passed",
      h("span", { class: "ramp" }, h("span", { style: "background:var(--seq-3)" })), "some runs passed",
      h("span", { class: "ramp" }, h("span", { style: "background:var(--seq-1)" })), "failed",
      h("span", { class: "ramp" }, h("span", { style: "background:repeating-linear-gradient(45deg,var(--axis) 0 2px,transparent 2px 5px)" })), "error",
      h("span", { class: "ramp" }, h("span", { style: "outline:1px dashed var(--grid)" })), "not run"));

    MATRIX = { order: taskIds, cellRows };
  }

  // ---------------------------------------------------------------- Quick Look: every answer to one task
  let MATRIX = null; // the task matrix's order and cells, shared with Quick Look
  function matrixIndex(rows) {
    const info = (id) => MODEL.tasks.get(id) || { id, level: 0, category: "" };
    const order = [...new Set(rows.filter((r) => !r.skipped).map((r) => r.task_id))]
      .sort((a, b) => info(a).level - info(b).level || CATS.indexOf(info(a).category) - CATS.indexOf(info(b).category));
    const cellRows = new Map();
    for (const r of rows) {
      if (r.skipped) continue;
      const k = cfgKey(r) + "§" + r.task_id;
      if (!cellRows.has(k)) cellRows.set(k, []);
      cellRows.get(k).push(r);
    }
    return { order, cellRows };
  }
  function openQuickLook(id) {
    if (!MATRIX) MATRIX = matrixIndex(ROWS);
    state.matrixSel = { task: id };
    renderQuickLook();
    const dlg = $("#quicklook");
    if (!dlg.open) dlg.showModal();
  }
  function quickLookStep(d) {
    if (!state.matrixSel || !MATRIX) return;
    const i = MATRIX.order.indexOf(state.matrixSel.task) + d;
    if (i < 0 || i >= MATRIX.order.length) return;
    state.matrixSel = { task: MATRIX.order[i] };
    renderQuickLook();
  }
  function renderQuickLook() {
    const det = $("#task-detail");
    const id = state.matrixSel && state.matrixSel.task;
    if (!id) return;
    for (const td of $$(".matrix td.sel")) td.classList.remove("sel");
    for (const td of $$(".matrix td[data-task]")) if (td.dataset.task === id) td.classList.add("sel");
    const ti = MODEL.tasks.get(id) || { id, level: 0, category: "" };
    const i = MATRIX.order.indexOf(id);
    const answers = CONFIGS.flatMap((c) => (MATRIX.cellRows.get(c.key + "§" + id) || []).map((r) => ({ c, r })));
    const passed = answers.filter((x) => x.r.pass && !x.r.error).length;
    det.innerHTML = "";
    det.append(
      h("div", { class: "modal-head" },
        h("div", null, h("h2", { class: "mono" }, id),
          h("div", { class: "ql-meta" }, [CAT_LABEL[ti.category] || ti.category, ti.level ? "level " + ti.level : "", `${passed} of ${answers.length} passed`].filter(Boolean).join(" · "))),
        h("div", { class: "ql-nav" },
          h("button", { type: "button", class: "mini", disabled: i <= 0, "aria-label": "Previous task", title: "Previous task (↑)", onclick: () => quickLookStep(-1) }, "↑"),
          h("button", { type: "button", class: "mini", disabled: i < 0 || i >= MATRIX.order.length - 1, "aria-label": "Next task", title: "Next task (↓)", onclick: () => quickLookStep(1) }, "↓"),
          i >= 0 ? h("span", null, `${i + 1} of ${MATRIX.order.length}`) : null,
          h("button", { type: "button", class: "tb-btn", "aria-label": "Close", onclick: () => $("#quicklook").close() }, "✕"))),
      h("div", { class: "modal-body" },
        h("div", { class: "prompt" }, ti.prompt || "(prompt not stored)"),
        ti.check && ti.check.type ? h("div", { class: "muted small" }, "Check: " + checkSummary(ti.check) + (ti.gold ? ` · a correct answer: ${ti.gold}` : "")) : null,
        h("div", { class: "ql-answers" }, answers.length ? answers.map(({ c, r }) => h("div", { class: "ql-row " + (r.error ? "error" : r.pass ? "pass" : "fail") },
          h("div", { class: "ql-cfg" }, state.compare.includes(c.key) ? h("span", { class: "swatch", style: `background:${colorOf(c.key)}` }) : null, c.model,
            h("span", { class: "muted" }, cfgWords(c) + (r.run > 1 ? ` · run ${r.run}` : ""))),
          h("div", { class: "ql-ans" }, r.error || r.response || "(empty)"),
          h("div", { class: "ql-res" }, h("span", { class: r.error ? "muted" : r.pass ? "ok" : "bad" }, r.error ? "error" : r.pass ? "✓ pass" : "✗ fail"),
            r.reason && !r.pass ? h("span", { class: "muted" }, r.reason) : null,
            h("span", { class: "muted" }, `${secs(r.seconds)} · ${r.completion_tokens || 0} tok`))))
          : h("p", { class: "muted" }, "No answers to this task in the current filters."))));
  }

  // ---------------------------------------------------------------- Answers: how each configuration did
  const mono = (name) => String(name || "?").replace(/^[^/]*\//, "").replace(/[^a-z0-9]/gi, "").slice(0, 2).toUpperCase();
  function renderPerfList() {
    const box = $("#perf-list");
    box.innerHTML = "";
    for (const c of CONFIGS) {
      const on = state.compare.includes(c.key);
      box.append(tile({
        ring: { rate: c.stats.acc, color: on ? colorOf(c.key) : null }, title: c.model,
        sub: `${cfgWords(c)} · ${c.stats.attempted} answers` + (c.stats.errors ? ` · ${c.stats.errors} error${c.stats.errors === 1 ? "" : "s"}` : ""),
        end: [pct(c.stats.acc), secs(c.stats.avgSec) + " per answer"], onclick: () => openModelDetail(c.key),
      }));
    }
  }
  // Detail (model): where one configuration breaks down, why, and its wrong answers
  function openModelDetail(key) {
    const c = CONFIGS.find((x) => x.key === key);
    if (!c) return;
    state.matrixSel = null;
    const det = $("#task-detail");
    det.innerHTML = "";
    const s = c.stats;
    const wrong = c.rows.filter((r) => !r.skipped && !r.error && !r.pass);
    det.append(
      h("div", { class: "modal-head" },
        h("div", null, h("h2", null, c.model), h("div", { class: "ql-meta" },
          `${cfgWords(c)} · ${pct(s.acc)} (range ${rangeText(s.ci)}) · ${secs(s.avgSec)} per answer · ${s.attempted} answers` + (s.errors ? ` · ${s.errors} errors` : ""))),
        h("button", { type: "button", class: "icon-x", "aria-label": "Close", onclick: () => $("#quicklook").close() }, "✕")),
      h("div", { class: "modal-body" },
        h("h3", null, "Where it breaks down"), focusHeat(c),
        h("h3", null, "Why it fails"), failReasons(c),
        h("h3", null, `Its wrong answers (${wrong.length})`),
        h("div", { class: "ql-answers" }, wrong.length ? wrong.slice(0, 200).map((r) => h("div", { class: "ql-row fail click", title: "Every answer to " + r.task_id,
          onclick: () => { if (!MATRIX) MATRIX = matrixIndex(ROWS); openQuickLook(r.task_id); } },
          h("div", { class: "ql-cfg mono" }, r.task_id, h("span", { class: "muted" }, `${CAT_LABEL[r.category] || r.category} · L${r.level}`)),
          h("div", { class: "ql-ans" }, r.response || "(empty)"),
          h("div", { class: "ql-res" }, h("span", { class: "bad" }, "✗ fail"), r.reason ? h("span", { class: "muted" }, r.reason) : null)))
          : h("p", { class: "muted" }, "None in the current filters."))));
    const dlg = $("#quicklook");
    if (!dlg.open) dlg.showModal();
  }

  function renderExplorer(rows) {
    const ex = state.explorer;
    const ctl = $("#explorer-controls");
    if (!ctl.dataset.ready) {
      ctl.dataset.ready = "1";
      ctl.append(
        h("input", { type: "search", placeholder: "Search answers, tasks, models…", id: "ex-q", oninput: (e) => { ex.q = e.target.value; ex.limit = 150; renderExplorer(filtered(MODEL)); } }),
        h("select", { id: "ex-result", onchange: (e) => { ex.result = e.target.value; ex.limit = 150; renderExplorer(filtered(MODEL)); } },
          h("option", { value: "all" }, "All results"), h("option", { value: "fail" }, "Failures"), h("option", { value: "pass" }, "Passes"),
          h("option", { value: "error" }, "Errors"), h("option", { value: "cap" }, "Token cap hits")),
        h("select", { id: "ex-config", onchange: (e) => { ex.config = e.target.value; ex.limit = 150; renderExplorer(filtered(MODEL)); } }));
    }
    const cs = $("#ex-config");
    cs.innerHTML = "";
    cs.append(h("option", { value: "" }, "All configurations"));
    for (const c of CONFIGS) cs.append(h("option", { value: c.key, selected: ex.config === c.key }, cfgLabel(c, true)));

    const q = ex.q.trim().toLowerCase();
    const list = rows.filter((r) => {
      if (r.skipped) return false;
      if (ex.config && cfgKey(r) !== ex.config) return false;
      if (ex.result === "fail" && (r.pass || r.error)) return false;
      if (ex.result === "pass" && !(r.pass && !r.error)) return false;
      if (ex.result === "error" && (!r.error || r.capped)) return false;
      if (ex.result === "cap" && !r.capped) return false;
      if (q && !(`${r.model} ${r.task_id} ${r.response} ${r.reason || ""} ${r.error || ""}`.toLowerCase().includes(q))) return false;
      return true;
    });
    const t = $("#explorer");
    t.innerHTML = "";
    t.append(h("thead", null, h("tr", null, ["Task", "Level", "Category", "Configuration", "Result", "Answer", "Time", "Tokens", "Tok/s"].map((x, i) =>
      h("th", { class: i >= 6 ? "num" : "" }, x)))));
    const tb = h("tbody");
    for (const r of list.slice(0, ex.limit)) {
      const task = MODEL.tasks.get(r.task_id);
      const tdTask = h("td", { class: "mono" }, r.task_id);
      if (task) attachTip(tdTask, esc(task.prompt));
      tb.append(h("tr", { title: "Open every answer to " + r.task_id, onclick: () => openQuickLook(r.task_id) }, tdTask, h("td", null, "L" + r.level), h("td", null, CAT_LABEL[r.category] || r.category),
        h("td", null, cfgLabel(r, true)),
        h("td", { class: r.error ? "bad" : r.pass ? "ok" : "bad" }, r.error ? "error" : r.pass ? "✓" : "✗ " + (r.reason || "")),
        h("td", { class: "wrap mono", style: "max-width:380px" }, (r.error || r.response || "(empty)").slice(0, 300)),
        h("td", { class: "num" }, secs(r.seconds)), h("td", { class: "num" }, r.completion_tokens), h("td", { class: "num" }, num(r.tokens_per_second, 1))));
    }
    t.append(tb);
    const more = $("#explorer-more");
    more.innerHTML = "";
    more.append(h("span", { class: "muted" }, `${Math.min(ex.limit, list.length)} of ${list.length} answers `));
    if (list.length > ex.limit) more.append(h("button", { type: "button", onclick: () => { ex.limit += 300; renderExplorer(filtered(MODEL)); } }, "Show more"));
  }

  // ---------------------------------------------------------------- saved runs view
  async function loadRunsMeta() {
    if (STATIC) {
      state.runsMeta = STATIC.runs.map((r) => ({ id: r.id, name: r.name, created: r.created, status: r.status, provider: r.provider,
        models: (r.settings && r.settings.models) || [], levels: (r.settings && r.settings.levels) || [], done: (r.results || []).length,
        profiles: (r.settings && r.settings.profiles && r.settings.profiles.length) ? r.settings.profiles
          : [...new Set((r.tasks || []).map((t) => t.profile || "default"))],
        total: r.total, passed: (r.results || []).filter((x) => x.pass && !x.error && !x.skipped).length,
        scored: (r.results || []).filter((x) => !x.skipped && !x.error && !isCapped(x)).length, imported: r.imported,
        model_info: r.model_info, app_version: r.app_version, task_sets: r.task_sets }));
      for (const r of STATIC.runs) state.loaded.set(r.id, r);
      state.selectedRuns = new Set(STATIC.runs.map((r) => r.id));
      return;
    }
    const res = await api("/api/runs");
    state.runsMeta = res.runs || [];
    ACROSS = null;
    const ids = new Set(state.runsMeta.map((r) => r.id));
    for (const id of [...state.selectedRuns]) if (!ids.has(id)) state.selectedRuns.delete(id);
    if (!state.selectedRuns.size && !store.get("selectedTouched", false)) {
      state.runsMeta.filter((r) => r.status !== "running").slice(0, 12).forEach((r) => state.selectedRuns.add(r.id));
    }
  }
  async function ensureLoaded() {
    if (STATIC) return;
    const need = [...state.selectedRuns].filter((id) => !state.loaded.has(id) || state.loaded.get(id).status === "running" || state.loaded.get(id).stale);
    await Promise.all(need.map(async (id) => { try { state.loaded.set(id, await api("/api/runs/" + id)); } catch (e) { state.selectedRuns.delete(id); } }));
  }
  // the Runs card: every saved run, grouped by day, and the way into a custom view
  const dayOf = (d) => {
    if (!d) return "Undated";
    const today = new Date(); today.setHours(0, 0, 0, 0);
    const day = new Date(d); day.setHours(0, 0, 0, 0);
    const diff = Math.round((today - day) / 864e5);
    return diff === 0 ? "Today" : diff === 1 ? "Yesterday" : day.toLocaleDateString([], { weekday: diff < 7 ? "long" : undefined, day: "numeric", month: "long", year: day.getFullYear() === today.getFullYear() ? undefined : "numeric" });
  };
  function renderRuns() {
    const box = $("#runs-list");
    box.innerHTML = "";
    const n = state.runsMeta.length;
    $("#runs-crumb").textContent = `Results · ${n} run${n === 1 ? "" : "s"}`;
    $("#runs-note").textContent = STATIC ? "This report is a snapshot of these runs." : state.info ? `Runs are saved as JSON in ${state.info.results_dir}.` : "";
    box.append(tile({ icon: "layers", title: "Custom view", sub: "Combine runs, then choose the models to compare", onclick: () => openCard("custom") }));
    if (!n) box.append(h("p", { class: "muted", style: "margin:8px" }, STATIC ? "This report contains no runs." : "No saved runs yet. Press ＋ in the dock to run a bench."));
    let lastDay = null;
    for (const r of state.runsMeta) {
      const created = r.created ? new Date(r.created) : null;
      const day = dayOf(created);
      if (day !== lastDay) { box.append(h("div", { class: "group-label" }, day)); lastDay = day; }
      const sets = (r.profiles && r.profiles.length ? r.profiles : ["default"]).map(profileLabel).join(", ");
      const models = r.models || [];
      const t = tile({
        ring: { rate: r.scored ? r.passed / r.scored : 0 }, title: r.name || r.id,
        // the time sits under the pass rate, so the line above never wraps mid-way; progress only shows when unfinished
        sub: [sets, models.length > 2 ? `${models.slice(0, 2).join(", ")} +${models.length - 2}` : models.join(", "), levelSpan(r.levels || []),
          r.status !== "done" ? r.status : "", r.total && r.done < r.total ? `${r.done}/${r.total} answered` : ""].filter(Boolean).join(" · "),
        end: [r.scored ? pct(r.passed / r.scored) : "–", [created ? created.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }).replace(/\s/g, "\u00a0") : "",
          r.errors ? `${r.errors}\u00a0errors` : ""].filter(Boolean).join(" · ")],
        onclick: () => openRun(r.id),
        menu: [["Open the result", () => openRun(r.id)],
          !STATIC && r.resumable && r.status !== "running" ? [`Resume: re-send ${r.resumable}`, () => resumeRun(r.id, r.name)] : null,
          STATIC ? null : ["Download HTML report", () => { location.href = "/api/report?ids=" + r.id; }],
          STATIC ? null : "-",
          STATIC ? null : ["Delete…", async () => {
            if (!confirm(`Delete "${r.name}"? Its results file is removed and this cannot be undone.`)) return;
            try { await api("/api/runs/" + r.id, { method: "DELETE" }); state.selectedRuns.delete(r.id); state.loaded.delete(r.id); await refreshAll(); toast("Deleted " + (r.name || r.id) + "."); }
            catch (e) { alert(e.message); }
          }, "danger", r.status === "running"]],
      });
      const tip = [models.map((m) => modelInfoText(m, (r.model_info || {})[m]) || m).join("\n\n"), r.app_version ? "LLM Strength Radar " + r.app_version : "",
        Object.entries(r.task_sets || {}).map(([p, hsh]) => `tasks ${profileLabel(p)}: ${hsh}`).join("\n"), r.error || ""].filter(Boolean).join("\n\n");
      if (tip) attachTip(t.querySelector(".t-sub"), esc(tip).replace(/\n/g, "<br>"));
      box.append(t);
    }
  }
  // open one run's result
  async function openRun(id) {
    state.selectedRuns = new Set([id]);
    state.excluded.clear(); state.compare = []; state.slots.clear();
    selectionChanged();
    await ensureLoaded();
    MODEL = null;
    openCard("result");
  }
  function selectionChanged() {
    store.set("selectedRuns", [...state.selectedRuns]);
    store.set("selectedTouched", true);
    MODEL = null;
  }

  // ---------------------------------------------------------------- new run view
  const runForm = { provider: "ollama", models: [], selected: new Set(), levels: new Set(), allLevels: true, loading: false,
    profiles: new Set(store.get("runProfiles", ["default"])) };
  async function loadModels() {
    const list = $("#model-list");
    const conn = $("#conn-status");
    list.innerHTML = '<div class="muted" style="padding:8px">Loading models…</div>';
    conn.className = "conn"; conn.textContent = "Connecting…";
    const p = presetOf(runForm.provider), local = runForm.provider === "ollama" || !!p.local;
    try {
      const free = runForm.provider === "openrouter" && $("#or-free").checked ? "&free=1" : "";
      const key = $("#p-key").value.trim(), url = $("#p-url").value.trim();
      const headers = {};
      if (key) headers["X-Api-Key"] = key;
      if (url && runForm.provider !== "ollama" && runForm.provider !== "openrouter") headers["X-Base-Url"] = url;
      const res = await api(`/api/models?provider=${encodeURIComponent(runForm.provider)}${free}`, { headers });
      runForm.models = res.models || [];
      const n = runForm.models.length;
      conn.className = "conn ok";
      conn.textContent = (local ? "Connected · " : "") + `${n} model${n === 1 ? "" : "s"}${local ? "" : " available"}`;
      renderModelList();
    } catch (e) {
      // a missing server is a state with a next step, not a raw error
      list.innerHTML = "";
      conn.className = "conn"; conn.textContent = "";
      list.append(h("div", { class: "conn-problem", role: "alert" },
        h("div", null, runForm.provider === "ollama"
          ? [h("b", null, "Ollama isn’t running. "), "Start it with ", h("code", null, "ollama serve"), " or open the Ollama app, then retry."]
          : local ? [h("b", null, `Can’t reach ${p.label || runForm.provider}. `), "Is the server running at that address?"]
            : [h("b", null, "Couldn’t load the model list. "), "Check the key. You can also type a model ID below."]),
        h("div", { class: "actions" }, h("button", { type: "button", onclick: loadModels }, "Retry")),
        h("details", null, h("summary", null, "Details"), e.message)));
      runForm.models = [];
      renderManualModels(list);
      updateEstimate();
    }
  }
  function renderModelList() {
    const q = $("#model-search").value.trim().toLowerCase();
    const list = $("#model-list");
    list.innerHTML = "";
    const listed = new Set(runForm.models.map((m) => m.id));
    runForm.manual = (runForm.manual || []).filter((id) => !listed.has(id));
    const shown = runForm.models.filter((m) => !q || m.id.toLowerCase().includes(q) || (m.name || "").toLowerCase().includes(q));
    renderManualModels(list);
    if (!shown.length && !(runForm.manual || []).length) list.append(h("div", { class: "muted", style: "padding:8px" }, runForm.models.length ? "No match." : "No models found."));
    for (const m of shown) {
      const badge = m.reasoning === "mandatory" ? "always thinks" : m.reasoning === "optional" ? "can think" : m.reasoning === "none" ? "no thinking" : "";
      const meta = [m.size ? (m.size / 1e9).toFixed(1) + " GB" : "", badge, m.context_length ? Math.round(m.context_length / 1000) + "k ctx" : ""].filter(Boolean).join(" · ");
      list.append(h("label", { class: "pick-card", title: m.id },
        h("input", { type: "checkbox", checked: runForm.selected.has(m.id), onchange: (e) => { e.target.checked ? runForm.selected.add(m.id) : runForm.selected.delete(m.id); updateEstimate(); } }),
        h("span", { class: "pc-name" }, m.id), h("span", { class: "pc-meta" }, historyBadge(m.id), meta || " ")));
    }
    updateEstimate();
  }
  // levels that have tasks in the chosen profiles, with their summed task counts
  function runLevels() {
    const counts = {};
    for (const p of infoProfiles()) {
      if (!runForm.profiles.has(p.id)) continue;
      for (const [l, n] of Object.entries(p.levels || {})) counts[l] = (counts[l] || 0) + n;
    }
    const ls = Object.keys(counts).map(Number).filter((l) => counts[l] > 0).sort((a, b) => a - b);
    return { levels: ls.length || state.info ? ls : LEVELS, counts };
  }
  function syncRunProfiles() {
    const ids = new Set(infoProfiles().map((p) => p.id));
    for (const p of [...runForm.profiles]) if (!ids.has(p)) runForm.profiles.delete(p);
    if (!runForm.profiles.size) runForm.profiles.add("default");
  }
  function renderRunProfiles() {
    const box = $("#run-profiles");
    if (!box) return;
    box.innerHTML = "";
    for (const p of infoProfiles()) {
      box.append(h("label", { class: "pick-card", title: p.description || null },
        h("input", { type: "checkbox", checked: runForm.profiles.has(p.id), onchange: (e) => {
          e.target.checked ? runForm.profiles.add(p.id) : runForm.profiles.delete(p.id);
          if (!runForm.profiles.size) { runForm.profiles.add(p.id); e.target.checked = true; }
          store.set("runProfiles", [...runForm.profiles]);
          syncRunLevels(); renderLevelChips(); updateEstimate(); renderRunProfiles();
          if (runForm.models.length || (runForm.manual || []).length) renderModelList();
        } }),
        h("span", { class: "pc-name" }, p.name || p.id, h("span", { class: "muted", style: "font-weight:400" }, ` · ${p.tasks} task${p.tasks === 1 ? "" : "s"}`)),
        h("span", { class: "pc-meta pc-desc" }, p.description || " ")));
    }
    const n = runForm.profiles.size;
    $("#profile-count").textContent = n > 1 ? `${n} selected` : "";
    $("#run-crumb").textContent = "Run · " + [...runForm.profiles].map(profileLabel).join(", ");
  }
  function syncRunLevels() {
    const { levels } = runLevels();
    // "all" follows the bench: switching to a bench with more levels selects them too
    if (runForm.allLevels) { runForm.levels = new Set(levels); return; }
    for (const l of [...runForm.levels]) if (!levels.includes(l)) runForm.levels.delete(l);
    if (!runForm.levels.size && levels.length) runForm.levels = new Set(levels);
  }
  function renderLevelChips() {
    const box = $("#level-chips");
    box.innerHTML = "";
    const { levels, counts } = runLevels();
    if (!levels.length) box.append(h("span", { class: "muted small" }, "The task library is empty. Add tasks under Tasks."));
    // range presets only when the bench has those levels ("6–10" means nothing on a 3-level bench)
    for (const b of $$("#run-form .presets [data-levels]")) {
      const v = b.dataset.levels, want = v === "all" ? levels : v.includes("-") ? levels.filter((l) => l >= +v.split("-")[0] && l <= +v.split("-")[1]) : levels.filter((l) => l === +v);
      b.hidden = v !== "all" && (!want.length || want.length === levels.length);
    }
    const names = new Map(((state.info && state.info.level_info) || []).map((x) => [x.level, x.name]));
    for (const l of levels) box.append(h("button", { type: "button", class: "chip", "aria-pressed": runForm.levels.has(l) ? "true" : "false",
      title: [names.get(l), counts[l] != null ? `${counts[l]} tasks` : ""].filter(Boolean).join(" · ") || null,
      onclick: () => { runForm.levels.has(l) ? runForm.levels.delete(l) : runForm.levels.add(l); runForm.allLevels = levels.every((x) => runForm.levels.has(x)); renderLevelChips(); updateEstimate(); } },
      "L" + l + (counts[l] != null && counts[l] !== 10 ? ` (${counts[l]})` : "")));
  }
  function formSettings() {
    return {
      profiles: [...runForm.profiles],
      models: [...runForm.selected],
      levels: [...runForm.levels].sort((a, b) => a - b),
      modes: $$('input[name="mode"]:checked').map((i) => i.value),
      variants: $$('input[name="variant"]:checked').map((i) => i.value),
      runs: Number($("#f-runs").value) || 1,
      temperature: Number($("#f-temp").value) || 0,
      max_tokens: Number($("#f-max").value) || 2048,
      think_max_tokens: Number($("#f-think-max").value) || 8000,
      timeout_seconds: Number($("#f-timeout").value) || 300,
      seed: 42,
    };
  }
  function updateEstimate() {
    const s = formSettings();
    const { counts } = runLevels();
    const taskCount = s.levels.reduce((sum, l) => sum + (counts[l] != null ? counts[l] : 10), 0);
    const n = s.models.length * s.modes.length * s.variants.length * taskCount * s.runs;
    $("#model-count").textContent = runForm.selected.size ? `${runForm.selected.size} selected` : "";
    const box = $("#estimate");
    box.innerHTML = "";
    if (!n) { box.textContent = "Choose at least one model, level, thinking mode and prompt."; return; }
    box.append(h("div", null, h("b", null, n.toLocaleString()), ` requests (${s.models.length} model${s.models.length > 1 ? "s" : ""} × ${s.modes.length} thinking × ${s.variants.length} prompt × ${taskCount} tasks × ${s.runs} run${s.runs > 1 ? "s" : ""}).`));
    const pinfo = presetOf(runForm.provider);
    if (runForm.provider !== "ollama" && !pinfo.local) {
      const gap = Number($("#p-interval").value) || pinfo.interval_seconds || 3.2;
      const min = Math.ceil((n * gap) / 60);
      box.append(h("div", null, `One request every ${gap}s, so this takes at least ~${min} min.`));
      if (runForm.provider === "openrouter") {
        if (gap < 3) box.append(h("div", { class: "warn" }, "That is faster than 20 requests a minute: expect rate-limit errors on free models."));
        if (n > 50) box.append(h("div", { class: "warn" }, `Free models allow 50 requests a day on accounts that have never bought $10 of credits (1,000 a day after). The run stops cleanly when the daily limit is reached and keeps what it has.`));
      } else if (gap < (pinfo.interval_seconds || 0)) {
        box.append(h("div", { class: "warn" }, `Faster than this provider's suggested ${pinfo.interval_seconds}s gap: expect rate-limit errors on a free tier.`));
      }
      if (runForm.provider !== "openrouter") box.append(h("div", null, "If a daily limit is reached the run stops cleanly; resume it the next day."));
    } else if (s.modes.includes("on")) {
      box.append(h("div", null, "Thinking runs can take minutes per answer on a laptop. Answers cut off by the thinking token cap are not scored."));
    }
  }
  // per-run provider settings from the form (OpenRouter only)
  function presetOf(name) {
    return ((state.info && state.info.providers) || []).find((p) => p.name === name) || { name, label: name };
  }
  function providerOptions(provider) {
    // the form describes the selected provider only
    if (provider === "ollama" || provider !== runForm.provider) return {};
    const p = presetOf(provider), o = {};
    if (!p.local) {
      o.interval_seconds = Number($("#p-interval").value) || p.interval_seconds || 3.2;
      const retries = $("#p-retries").value;
      if (retries !== "") o.retries = Number(retries);
    }
    const key = $("#p-key").value.trim();
    if (key) o.api_key = key;
    const url = $("#p-url").value.trim();
    if (url && provider !== "openrouter") o.base_url = url;
    return o;
  }
  // This Mac / Cloud: the provider menu lists one kind at a time
  const providerKind = (p) => (p.local || p.name === "ollama" ? "local" : "cloud");
  function fillProviderSelect(kind) {
    const sel = $("#provider-select");
    sel.innerHTML = "";
    const provs = (state.info && state.info.providers) || [{ name: "ollama", label: "Ollama (local)", local: true }];
    for (const p of provs) if (!p.builder_only && providerKind(p) === kind) sel.append(h("option", { value: p.name }, p.label + (p.key_set ? " ✓" : "")));
    for (const b of $$("#where-seg button")) b.setAttribute("aria-pressed", b.dataset.kind === kind ? "true" : "false");
  }
  function selectKind(kind) {
    const provs = (state.info && state.info.providers) || [];
    const saved = store.get("provider-" + kind, null);
    const p = provs.find((x) => x.name === saved && providerKind(x) === kind) || provs.find((x) => providerKind(x) === kind);
    if (p) selectProvider(p.name);
  }
  function selectProvider(name) {
    runForm.provider = name; runForm.selected.clear(); runForm.manual = [];
    const p = presetOf(name);
    const kind = providerKind(Object.assign({ name }, p));
    fillProviderSelect(kind);
    store.set("provider-" + kind, name);
    $("#provider-select").value = name;
    $("#remote-options").hidden = name === "ollama";
    $("#url-field").hidden = !p.url_editable;
    $("#p-url").value = p.base_url || "";
    $("#key-field").hidden = !(p.needs_key || p.key_env);
    $("#p-key").value = "";
    $("#key-state").textContent = p.key_env ? (p.key_set ? `(${p.key_env} is set — leave empty to use it)` : `(${p.key_env} is not set)`) : "";
    $("#free-field").hidden = name !== "openrouter";
    $("#pace-fields").hidden = $("#pace-note").hidden = !!p.local;
    $("#p-interval").value = p.interval_seconds || 3.2;
    const note = $("#provider-note");
    note.innerHTML = "";
    if (p.note) note.append(p.note + " ");
    if (p.keys_url && !p.key_set) note.append(h("a", { href: p.keys_url, target: "_blank", rel: "noopener" }, "Get a key"));
    store.set("provider", name);
    loadModels();
    loadRunHistory();
  }
  // each model's latest pass rate on the chosen benches (Models across apps data: errors and cut-off answers left out)
  async function loadRunHistory() {
    try { runForm.history = await api("/api/across"); } catch (e) { runForm.history = null; }
    if (runForm.models.length || (runForm.manual || []).length) renderModelList();
  }
  function modelHistory(id) {
    const hist = runForm.history;
    if (!hist) return null;
    let p = 0, n = 0;
    const parts = [];
    for (const row of hist.rows || []) {
      if (row.model !== id || (row.provider || "ollama") !== runForm.provider) continue;
      for (const prof of runForm.profiles) {
        const c = (row.cells || {})[prof];
        if (!c || !c.scored) continue;
        p += c.passed; n += c.scored;
        parts.push(`${profileLabel(prof)} · ${row.mode === "on" ? "thinking" : row.mode === "off" ? "no thinking" : "default thinking"} · ${row.variant === "example" ? "example" : "plain"}: ` +
          `${c.passed}/${c.scored} (${pct(c.passed / c.scored)})${c.current ? "" : ", older bench version"}`);
      }
    }
    return n ? { rate: p / n, passed: p, scored: n, parts } : null;
  }
  function historyBadge(id) {
    const hst = modelHistory(id);
    if (!hst) return null;
    const band = hst.rate >= 0.8 ? "hi" : hst.rate >= 0.5 ? "mid" : "lo";
    return h("span", { class: "pc-hist " + band, title: "Latest pass rate on the selected bench" + (runForm.profiles.size > 1 ? "es" : "") +
      " (cut-off answers and errors not counted):\n" + hst.parts.join("\n") }, pct(hst.rate) + " before");
  }
  function renderManualModels(list) {
    for (const id of runForm.manual || []) {
      list.append(h("label", { class: "pick-card", title: id },
        h("input", { type: "checkbox", checked: runForm.selected.has(id), onchange: (e) => { e.target.checked ? runForm.selected.add(id) : runForm.selected.delete(id); updateEstimate(); } }),
        h("span", { class: "pc-name" }, id), h("span", { class: "pc-meta" }, historyBadge(id), "added by you")));
    }
  }
  async function resumeRun(id, name) {
    const meta = state.runsMeta.find((r) => r.id === id) || {};
    const provider = meta.provider || runForm.provider; // options only apply if the form shows the same provider
    try {
      const res = await api(`/api/runs/${id}/resume`, { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(providerOptions(provider)) });
      const seen = state.active && state.active.id === id;
      state.active = { id, name: name || meta.name || id, done: seen ? state.active.done : 0, total: res.requests, resuming: true };
      if (!seen) { state.feed = []; resetLanes(); }
      state.lastFinished = null;
      state.loaded.delete(id);
      setStack(["home", "running"]);
      await refreshMeta();
    } catch (e) { alert(e.message); }
  }

  async function startRun(e) {
    e.preventDefault();
    const err = $("#form-error");
    err.textContent = "";
    const settings = formSettings();
    if (!settings.models.length || !settings.levels.length || !settings.modes.length || !settings.variants.length) {
      err.textContent = "Choose at least one model, level, thinking mode and prompt.";
      return;
    }
    const body = Object.assign({ provider: runForm.provider, name: $("#f-name").value.trim(), settings }, providerOptions(runForm.provider));
    $("#start-btn").disabled = true;
    try {
      state.lastFinished = null;
      state.active = { id: "", name: body.name || "Starting…", done: 0, total: 0 };
      resetLanes();
      setStack(["home", "running"]);
      const meta = await api("/api/runs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
      // progress events may already have arrived for this run: keep them
      const seen = state.active && state.active.id === meta.id;
      state.active = Object.assign({}, meta, seen ? { done: state.active.done } : {});
      if (!seen) { state.feed = []; resetLanes(); }
      renderProgress();
      await refreshMeta();
    } catch (ex) {
      if (state.active && !state.active.id) state.active = null;
      setStack(["home", "run"]);
      $("#form-error").textContent = ex.message;
    } finally {
      $("#start-btn").disabled = false;
      renderDock();
    }
  }

  // live lanes: one per configuration, one cell per answer, in arrival order
  function resetLanes() { state.lanes = new Map(); }
  function addToLanes(r) {
    if (!r) return;
    if (!state.lanes) resetLanes();
    const prof = r.profile && r.profile !== "default" ? r.profile : "";
    const k = [r.model, r.mode || "default", r.variant || "plain", prof].join("|");
    if (!state.lanes.has(k)) state.lanes.set(k, { model: r.model, mode: r.mode || "default", variant: r.variant || "plain", profile: prof, cells: [], p: 0, n: 0, sec: 0 });
    const lane = state.lanes.get(k);
    const kind = r.skipped ? "s" : r.error ? "e" : r.pass ? "p" : isCapped(r) ? "c" : "f";
    lane.cells.push(kind);
    (lane.results = lane.results || []).push(r);
    if (kind === "p" || kind === "f") { lane.n++; if (kind === "p") lane.p++; lane.sec += r.seconds || 0; }
  }
  function renderLanes(box) {
    if (!state.lanes || !state.lanes.size) {
      if (!box.firstChild) box.append(h("p", { class: "muted", style: "margin:0" }, "A row per model fills in as answers arrive."));
      return;
    }
    if (box.firstChild && box.firstChild.tagName === "P") box.innerHTML = "";
    for (const [k, lane] of state.lanes) {
      let row = [...box.children].find((el) => el.dataset.lane === k);
      if (!row) {
        row = h("div", { class: "lane", "data-lane": k },
          h("span", { class: "ic sm" }, mono(lane.model)),
          h("div", { class: "lane-name", title: lane.model }, lane.model, h("span", { class: "muted" }, [lane.mode === "on" ? "thinking on" : lane.mode === "off" ? "thinking off" : "default thinking",
            lane.variant === "example" ? "worked example" : "plain prompt", lane.profile ? profileLabel(lane.profile) : ""].filter(Boolean).join(" · "))),
          h("div", { class: "lane-cells" }), h("div", { class: "lane-rate" }));
        box.append(row);
      }
      const cells = row.children[2];
      // append only the new cells, so earlier ones don't animate again
      for (let i = cells.childElementCount; i < lane.cells.length; i++) {
        const kind = lane.cells[i], r = (lane.results || [])[i];
        const cell = h("i", { class: kind, "aria-label": CELL_NAME[kind] });
        if (r) attachTip(cell, () => cellTip(r, kind));
        cells.append(cell);
      }
      const rate = row.children[3];
      rate.innerHTML = "";
      rate.append(h("b", null, lane.n ? pct(lane.p / lane.n) : "–"), h("span", null, lane.n ? secs(lane.sec / lane.n) : ""));
    }
  }
  const CELL_NAME = { p: "pass", f: "fail", e: "error", s: "skipped", c: "cut off by the token cap" };
  // hover card for a runner cell: what was asked, what came back and why it was scored that way
  function cellTip(r, kind) {
    const head = { p: "Pass", f: "Fail", e: "Error", s: "Skipped", c: "Cut off: not counted" }[kind];
    const why = kind === "f" ? r.reason : kind === "c" ? `The model hit the token cap before finishing${r.reasoning_chars ? ` (${r.reasoning_chars.toLocaleString()} characters of thinking)` : ""}. Raise max tokens to score it.`
      : kind === "e" || kind === "s" ? r.error : "";
    const ans = (r.response || "").trim();
    return `<b>${esc(head)}</b> <span class="t-sub">· L${esc(r.level)} · ${esc(r.task_id)}</span>` +
      (why ? `<div class="tip-why">${esc(why)}</div>` : "") +
      (kind !== "e" && kind !== "s" ? `<pre class="tip-log">${esc(ans ? (ans.length > 600 ? ans.slice(0, 600) + "…" : ans) : "(empty answer)")}</pre>` : "") +
      `<span class="t-sub">${secs(r.seconds)} · ${(r.completion_tokens || 0).toLocaleString()} tokens${r.done_reason ? " · stop: " + esc(r.done_reason) : ""}</span>`;
  }
  // the Running card: the latest run, live or just finished
  function renderProgress() {
    renderDock();
    const a = state.active;
    const cur = a || state.lastFinished;
    const box = $("#progress-body");
    if (!cur) {
      $("#running-crumb").textContent = "Running";
      $("#running-title").textContent = "No run in progress.";
      box.innerHTML = "";
      box.dataset.run = "";
      box.append(h("div", { class: "empty-state" }, h("div", null, "Start one from the dock's ＋."),
        h("button", { type: "button", class: "primary", onclick: () => setStack(["home", "run"]) }, "Run a bench")));
      return;
    }
    const id = cur.id || cur.run_id || "";
    if (box.dataset.run !== id || !box.querySelector("#lv-lanes")) {
      box.dataset.run = id;
      box.innerHTML = "";
      box.append(
        h("div", { class: "strip strip-wrap" }, h("div", { class: "progress-track" }, h("div", { class: "progress-fill", id: "lv-fill" })), h("b", { id: "lv-pct" })),
        h("div", { class: "cv-actions spread" }, h("div", { class: "muted", id: "lv-line" }), h("div", { class: "actions", id: "lv-actions" })),
        h("div", { id: "lv-hint" }),
        h("div", { class: "lanes", id: "lv-lanes" }),
        h("details", { class: "tile tile-more" }, h("summary", null, "Log: the latest 200 answers"), h("div", { class: "feed", id: "lv-feed" })));
    }
    const done = cur.done || 0, total = cur.total || 0;
    const feed = state.feed || [];
    const capped = feed.filter(isCapped);
    const att = feed.filter((r) => !r.skipped && !r.error && !isCapped(r));
    const errs = feed.filter((r) => !r.skipped && r.error);
    const passed = att.filter((r) => r.pass).length;
    const busy = errs.some((r) => /rate-limited|^not run/.test(r.error));
    const name = cur.name || (state.runsMeta.find((r) => r.id === id) || {}).name || id || "Starting…";
    $("#running-crumb").textContent = (a ? (cur.resuming ? "Resuming · " : "Running · ") : `Finished · ${cur.status || ""} · `) + name;
    $("#running-title").textContent = total ? `${done} of ${total} answers.` : "Starting…";
    $("#lv-fill").style.width = `${total ? (done / total) * 100 : 0}%`;
    $("#lv-pct").textContent = total ? Math.round((done / total) * 100) + "%" : "";
    $("#lv-line").textContent = `${att.length ? pct(passed / att.length) : "–"} of answers passed` +
      (errs.length ? ` · ${errs.length} error${errs.length > 1 ? "s" : ""} (not scored)` : "") +
      (capped.length ? ` · ${capped.length} cut off by the token cap (not scored)` : "") + (cur.error ? ` · ${cur.error}` : "");
    const hint = $("#lv-hint");
    hint.innerHTML = "";
    if (busy) hint.append(h("div", { class: "banner warn-note" }, BUSY_HINT));
    const tool = toolOf((cur.profiles || [])[0]);
    if (tool && !a && cur.status === "done") hint.append(h("div", { class: "note" }, `Go back to ${tool.name}: its model menu now shows this ranking. For ${tool.name} on another computer, `, saveResults(tool.id, "save"), " or ", copyResults(tool.id, "copy"), " the results and import them there."));
    const openResults = async () => {
      const rid = cur.id || cur.run_id;
      state.selectedRuns = new Set([rid]); state.excluded.clear(); selectionChanged(); state.loaded.delete(rid);
      await refreshAll();
      state.screen = "pick";
      setStack(["home", "runs", "result"]);
    };
    const acts = $("#lv-actions");
    acts.innerHTML = "";
    acts.append(...[
      a ? h("button", { type: "button", class: "danger", onclick: async () => { try { await api(`/api/runs/${a.id}/cancel`, { method: "POST" }); } catch (e) { alert(e.message); } } }, "Stop, keep results") : null,
      !a && cur.resumable > 0 ? h("button", { type: "button", onclick: () => resumeRun(cur.id, cur.name) }, `Resume: re-send ${cur.resumable}`) : null,
      !a ? h("button", { type: "button", onclick: () => setStack(["home", "run"]) }, "New run") : null,
      h("button", { type: "button", class: a ? "" : "primary", disabled: !(cur.id || cur.run_id), onclick: openResults }, a ? "Results so far" : "See results →"),
    ].filter(Boolean));
    renderLanes($("#lv-lanes"));
    const list = $("#lv-feed");
    list.innerHTML = "";
    for (const r of feed.slice(-200).reverse()) {
      list.append(h("div", { class: "feed-row" },
        h("span", { class: r.skipped || isCapped(r) ? "muted" : r.error ? "bad" : r.pass ? "ok" : "bad" },
          r.skipped ? "skip" : r.error ? (/^not run/.test(r.error) ? "not sent" : "error") : r.pass ? "pass" : isCapped(r) ? "cut off" : "fail"),
        h("span", { class: "resp", title: r.error || r.response }, `${r.model} · ${r.mode} · ${r.variant} · ${r.task_id} — ${r.skipped ? r.error : (r.error || r.response || "(empty)")}`),
        h("span", { class: "num muted" }, secs(r.seconds)), h("span", { class: "num muted" }, (r.completion_tokens || 0) + " tok")));
    }
  }
  // handleEvent applies one server event; window.__bench.simulate feeds it fake ones for testing
  function handleEvent(ev) {
    if (ev.type === "progress") {
      if (!state.active || state.active.id !== ev.run_id) {
        state.active = { id: ev.run_id, name: "", done: 0, total: ev.total };
        state.feed = []; resetLanes(); state.lastFinished = null;
        if (top() === "home") setTimeout(renderHome); // Home shows the run in progress
      }
      state.active.done = ev.done; state.active.total = ev.total;
      (state.feed = state.feed || []).push(ev.result);
      if (state.feed.length > 2000) state.feed.splice(0, 500);
      addToLanes(ev.result);
      renderProgress();
    } else if (ev.type === "status") {
      state.lastFinished = Object.assign({}, state.active || {}, { id: ev.run_id, status: ev.status, error: ev.error, done: ev.done, total: ev.total,
        errors: ev.errors || 0, resumable: ev.resumable || 0 });
      state.active = null;
      // keep the copy we have until the fresh one arrives: deleting it here left the graphs empty
      // if anything redrew the result before refreshAll finished
      const had = state.loaded.get(ev.run_id);
      if (had) had.stale = true;
      renderProgress();
      toast(ev.status === "done" ? "The run finished. Open it from the Running card or Results." : `The run ${ev.status}` + (ev.error ? `: ${ev.error}` : "."));
      if (!STATIC) refreshAll();
    }
  }
  function connectEvents() {
    if (STATIC || !window.EventSource) return;
    const es = new EventSource("/api/events");
    es.onmessage = (m) => {
      let ev;
      try { ev = JSON.parse(m.data); } catch (e) { return; }
      handleEvent(ev);
    };
  }

  // ---------------------------------------------------------------- task library view
  const lib = { profile: store.get("libProfile", "default"), data: null, q: "", level: "", cat: "", type: "", flash: null, tab: "tasks" };
  // every task-library call goes through libURL, so it always edits the selected profile
  const libURL = (path) => path + (path.includes("?") ? "&" : "?") + "profile=" + encodeURIComponent(lib.profile);
  const CHECK_TYPES = { equals: "Exact answer", one_of: "One of several answers", numeric: "Number (with tolerance)",
    contains: "Contains all of", regex: "Pattern (regex)", words: "Word count", json_keys: "JSON keys", json_schema: "JSON schema" };
  const splitLines = (s) => String(s || "").split("\n").map((x) => x.trim()).filter(Boolean);
  const splitList = (s) => String(s || "").split(",").map((x) => x.trim()).filter(Boolean);

  async function loadLibrary() {
    try { lib.data = await api(libURL("/api/library")); }
    catch (e) {
      if (lib.profile === "default") throw e;
      lib.profile = "default"; store.set("libProfile", "default"); // the remembered profile was deleted
      lib.data = await api(libURL("/api/library"));
    }
    applyCategories(lib.data.categories);
  }
  function selectLibProfile(id) {
    lib.profile = id; store.set("libProfile", id);
    lib.q = lib.level = lib.cat = lib.type = "";
    return libraryChanged();
  }
  // after any change: reload the library and everything that depends on it
  async function libraryChanged(flash) {
    if (flash) lib.flash = flash;
    await loadLibrary();
    try {
      state.info = await api("/api/info");
      applyInfo();
      renderRunProfiles(); renderLevelChips(); updateEstimate();
    } catch (e) { /* keep the old info */ }
    MODEL = null;
    renderLibrary();
    if (["level", "benches", "meta", "newbench"].includes(top())) renderCard(top());
  }
  function libLevels() {
    const set = new Set(lib.data.tasks.map((t) => t.level));
    for (const x of lib.data.levels) set.add(x.level);
    return [...set].sort((a, b) => a - b);
  }
  function levelInfo(n) { return lib.data.levels.find((x) => x.level === n) || { level: n }; }
  function checkSummary(c) {
    switch (c.type) {
      case "equals": return "= " + c.expected;
      case "regex": return "/" + c.pattern + "/";
      case "words": return `${c.words} words` + (c.any_word && c.any_word.length ? ` incl. ${c.any_word.slice(0, 3).join("/")}${c.any_word.length > 3 ? "…" : ""}` : "");
      case "json_keys": return "JSON {" + (c.keys || []).join(", ") + "}";
      case "one_of": return "∈ " + (c.one_of || []).join(" | ");
      case "numeric": return "≈ " + c.expected + (c.tolerance ? " ± " + c.tolerance : "");
      case "contains": return [(c.contains || []).length ? "∋ " + c.contains.join(", ") : "", (c.excludes || []).length ? "∌ " + c.excludes.join(", ") : ""].filter(Boolean).join(" · ");
      case "json_schema": return "JSON schema";
      default: return c.type;
    }
  }
  function libFiltered() {
    const q = lib.q.trim().toLowerCase();
    return lib.data.tasks.filter((t) => (!lib.level || t.level === Number(lib.level)) && (!lib.cat || t.category === lib.cat) &&
      (!lib.type || t.check.type === lib.type) &&
      (!q || [t.id, t.prompt, t.gold, t.category, CAT_LABEL[t.category]].join(" ").toLowerCase().includes(q)));
  }
  async function libCall(fn) {
    try { return await fn(); } catch (e) { alert(e.message); return null; }
  }

  function renderLibrary() {
    if (!lib.data) return;
    const d = lib.data, ro = !d.writable;
    const nLevels = libLevels().length;
    const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
    $("#lib-summary").textContent = `Bench · ${plural(d.tasks.length, "task", "tasks")} in ${plural(nLevels, "level", "levels")} and ${plural(d.categories.length, "category", "categories")}` +
      (d.dir ? ` · stored in ${d.dir}/` : " · built-in set");
    renderProfileBar();
    const note = $("#lib-note");
    const msgs = [];
    if (ro) msgs.push("Read-only: the app was started without a task folder. Start it with -tasks <folder> to edit tasks.");
    else if (!d.tasks.length && !d.categories.length) msgs.push("This profile is empty. Add a category below, then tasks — or use “Prompt for AI…” to have an assistant draft both from the profile's description.");
    else if (!d.on_disk) msgs.push(`Showing the built-in tasks. Your first change saves the whole set to ${d.dir}/ and the app uses that folder from then on.`);
    note.hidden = !msgs.length;
    note.innerHTML = "";
    msgs.forEach((m, i) => { if (i) note.append(h("br")); note.append(m); });
    if (lib.flash) toast(lib.flash);
    lib.flash = null;
    for (const id of ["#lib-new", "#lib-import", "#lib-ai"]) $(id).disabled = ro;
    showLibTab();
    renderBenchStrip();
    renderCoverage();
    renderLibFilters();
    renderLibTable();
    renderLibLevels();
    renderLibCats();
  }

  function renderCoverage() {
    const box = $("#lib-coverage");
    box.innerHTML = "";
    const d = lib.data, levels = libLevels();
    const count = new Map();
    for (const t of d.tasks) { const k = t.category + "|" + t.level; count.set(k, (count.get(k) || 0) + 1); }
    const max = Math.max(1, ...count.values());
    const pick = (cat, level) => { lib.cat = cat ?? lib.cat; lib.level = level ?? lib.level; lib.tab = "tasks"; showLibTab(); renderLibFilters(); renderLibTable(); };
    const t = h("table", { class: "heat cover" });
    t.append(h("thead", null, h("tr", null, h("th"),
      levels.map((l) => h("th", { class: "click", title: levelInfo(l).name || "Show level " + l, onclick: () => pick("", String(l)) }, "L" + l)),
      h("th", null, "Total"))));
    const tb = h("tbody");
    for (const c of d.categories) {
      const tr = h("tr", null, h("th", { class: "click", title: c.description || "Show " + c.id, onclick: () => pick(c.id, "") }, CAT_LABEL[c.id] || c.id));
      let total = 0;
      for (const l of levels) {
        const n = count.get(c.id + "|" + l) || 0;
        total += n;
        const td = h("td", { class: n ? "click" : "empty-cell click", style: n ? seqStyle(0.15 + 0.6 * (n / max)) : "",
          onclick: () => pick(c.id, String(l)) }, n || "");
        attachTip(td, `<b>${esc(CAT_LABEL[c.id] || c.id)} · L${l}</b><br>${n} task${n === 1 ? "" : "s"}${n ? "" : " — none yet"}`);
        tr.append(td);
      }
      tr.append(h("td", { class: "total" }, total));
      tb.append(tr);
    }
    const tot = h("tr", null, h("th", null, "Total"));
    for (const l of levels) tot.append(h("td", { class: "total" }, d.tasks.filter((x) => x.level === l).length));
    tot.append(h("td", { class: "total" }, h("b", null, d.tasks.length)));
    tb.append(tot);
    t.append(tb);
    box.append(t);
  }

  function renderLibFilters() {
    const opt = (v, label, cur) => h("option", { value: v, selected: String(cur) === String(v) }, label);
    const lv = $("#lib-level"); lv.innerHTML = "";
    lv.append(opt("", "All levels", lib.level), libLevels().map((l) => opt(l, "Level " + l + (levelInfo(l).name ? " · " + levelInfo(l).name : ""), lib.level)));
    const ct = $("#lib-cat"); ct.innerHTML = "";
    ct.append(opt("", "All categories", lib.cat), lib.data.categories.map((c) => opt(c.id, CAT_LABEL[c.id] || c.id, lib.cat)));
    const ty = $("#lib-type"); ty.innerHTML = "";
    ty.append(opt("", "All checks", lib.type), Object.entries(CHECK_TYPES).map(([k, v]) => opt(k, v, lib.type)));
    $("#lib-q").value = lib.q;
  }

  function renderLibTable() {
    const list = libFiltered();
    const all = lib.data.tasks.length;
    $("#lib-count").textContent = list.length === all ? `(${all})` : `(${list.length} of ${all})`;
    const t = $("#lib-table");
    t.innerHTML = "";
    t.append(h("thead", null, h("tr", null, ["ID", "Level", "Category", "Prompt", "Check", "Example", "Used in runs"].map((x) => h("th", null, x)))));
    const tb = h("tbody");
    if (!list.length) tb.append(h("tr", null, h("td", { colspan: 7, class: "muted" }, all ? "No task matches the filters." : "No tasks yet. Add one, or import a JSON file.")));
    const sorted = [...list].sort((a, b) => a.level - b.level || CATS.indexOf(a.category) - CATS.indexOf(b.category) || a.id.localeCompare(b.id));
    for (const task of sorted) {
      const used = (lib.data.usage || {})[task.id] || 0;
      tb.append(h("tr", { class: "selectable", onclick: () => openTaskEditor(task), title: "Edit " + task.id },
        h("td", { class: "mono" }, task.id),
        h("td", null, "L" + task.level),
        h("td", null, CAT_LABEL[task.category] || task.category),
        h("td", { class: "lib-prompt" }, task.prompt.length > 160 ? task.prompt.slice(0, 157) + "…" : task.prompt),
        h("td", { class: "mono lib-check", title: checkSummary(task.check) }, checkSummary(task.check)),
        h("td", null, task.example ? h("span", { class: "ok" }, "✓") : h("span", { class: "muted", title: "Runs with the worked-example prompt will fail on this task" }, "none")),
        h("td", { class: "num" }, used || "–")));
    }
    t.append(tb);
  }

  function renderLibLevels() {
    const box = $("#lib-levels");
    box.innerHTML = "";
    const d = lib.data, ro = !d.writable;
    const t = h("table", { class: "grid compact" });
    t.append(h("thead", null, h("tr", null, ["Level", "Name", "Description", "Tasks", ""].map((x) => h("th", null, x)))));
    const tb = h("tbody");
    const save = (n, patch) => libCall(async () => {
      const cur = levelInfo(n);
      await api(libURL("/api/library/levels/" + n), { method: "PUT", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: cur.name || "", description: cur.description || "", ...patch }) });
      await libraryChanged();
    });
    for (const l of libLevels()) {
      const x = levelInfo(l), n = d.tasks.filter((t) => t.level === l).length;
      tb.append(h("tr", null,
        h("td", null, h("b", null, "L" + l)),
        h("td", { class: "lib-name" }, h("input", { type: "text", value: x.name || "", placeholder: "e.g. Warm-up", disabled: ro, "aria-label": `Level ${l} name`,
          onchange: (e) => save(l, { name: e.target.value }) })),
        h("td", { class: "lib-desc" }, h("input", { type: "text", value: x.description || "", placeholder: "What makes this level hard", disabled: ro,
          "aria-label": `Level ${l} description`, onchange: (e) => save(l, { description: e.target.value }) })),
        h("td", { class: "num" }, n),
        h("td", null, h("button", { type: "button", class: "danger", disabled: ro || n > 0, title: n ? "Move or delete its tasks first" : "Remove this level",
          onclick: () => libCall(async () => { await api(libURL("/api/library/levels/" + l), { method: "DELETE" }); await libraryChanged(); }) }, "Remove"))));
    }
    const used = new Set(libLevels());
    const free = Array.from({ length: d.max_level }, (_, i) => i + 1).filter((l) => !used.has(l));
    if (!ro && free.length) {
      const num = h("select", { "aria-label": "New level number" }, free.map((l) => h("option", { value: l }, "L" + l)));
      const name = h("input", { type: "text", placeholder: "Name (optional)" });
      tb.append(h("tr", null, h("td", null, num), h("td", { class: "lib-name" }, name), h("td", { colspan: 2, class: "muted small" }, "Add a level, then give tasks this level."),
        h("td", null, h("button", { type: "button", onclick: () => save(Number(num.value), { name: name.value }) }, "Add"))));
    }
    t.append(tb);
    box.append(t);
  }

  function renderLibCats() {
    const box = $("#lib-cats");
    box.innerHTML = "";
    const d = lib.data, ro = !d.writable;
    const t = h("table", { class: "grid compact" });
    t.append(h("thead", null, h("tr", null, ["", "ID", "Label", "Description", "Tasks", ""].map((x) => h("th", null, x)))));
    const tb = h("tbody");
    const put = (c, patch) => libCall(async () => {
      await api(libURL("/api/library/categories/" + encodeURIComponent(c.id)), { method: "PUT", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ label: c.label || "", description: c.description || "", ...patch }) });
      await libraryChanged();
    });
    const move = (i, dir) => libCall(async () => {
      const ids = d.categories.map((c) => c.id);
      [ids[i], ids[i + dir]] = [ids[i + dir], ids[i]];
      await api(libURL("/api/library/categories"), { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ order: ids }) });
      await libraryChanged();
    });
    d.categories.forEach((c, i) => {
      const n = d.tasks.filter((t) => t.category === c.id).length;
      tb.append(h("tr", null,
        h("td", { class: "order" },
          h("button", { type: "button", class: "mini", disabled: ro || i === 0, title: "Move up", "aria-label": "Move up", onclick: () => move(i, -1) }, "↑"),
          h("button", { type: "button", class: "mini", disabled: ro || i === d.categories.length - 1, title: "Move down", "aria-label": "Move down", onclick: () => move(i, 1) }, "↓")),
        h("td", { class: "mono" }, c.id),
        h("td", { class: "lib-name" }, h("input", { type: "text", value: c.label || "", placeholder: c.id, disabled: ro, "aria-label": `${c.id} label`, onchange: (e) => put(c, { label: e.target.value }) })),
        h("td", { class: "lib-desc" }, h("input", { type: "text", value: c.description || "", disabled: ro, "aria-label": `${c.id} description`,
          placeholder: "One sentence, also given to the AI prompt", onchange: (e) => put(c, { description: e.target.value }) })),
        h("td", { class: "num" }, n),
        h("td", null, h("button", { type: "button", class: "danger", disabled: ro || n > 0, title: n ? "Move or delete its tasks first" : "Delete this category",
          onclick: () => libCall(async () => { await api(libURL("/api/library/categories/" + encodeURIComponent(c.id)), { method: "DELETE" }); await libraryChanged(); }) }, "Delete"))));
    });
    if (!ro) {
      const id = h("input", { type: "text", placeholder: "new_id", spellcheck: "false", "aria-label": "New category id" });
      const label = h("input", { type: "text", placeholder: "Label", "aria-label": "New category label" });
      const desc = h("input", { type: "text", placeholder: "Description", "aria-label": "New category description" });
      tb.append(h("tr", null, h("td"), h("td", { class: "lib-id" }, id), h("td", { class: "lib-name" }, label), h("td", { class: "lib-desc" }, desc), h("td"),
        h("td", null, h("button", { type: "button", onclick: () => {
          if (!id.value.trim()) { id.focus(); return; }
          put({ id: id.value.trim().toLowerCase() }, { label: label.value, description: desc.value });
        } }, "Add"))));
    }
    t.append(tb);
    box.append(t);
  }

  // ---- profiles
  function infoProfiles() {
    const list = state.info && state.info.profiles;
    return list && list.length ? list : [{ id: "default", name: "Default", levels: (state.info && state.info.levels) || {}, tasks: 0, default: true }];
  }
  function applyInfo() {
    PROFILE_NAME = {};
    for (const p of infoProfiles()) PROFILE_NAME[p.id] = p.name || p.id;
    applyCategories(state.info.category_info);
    addLevels(infoProfiles().flatMap((p) => Object.keys(p.levels || {}).map(Number)));
    syncRunProfiles(); syncRunLevels();
  }
  // the Bench card's header: its name, description, system prompt, and a ··· menu
  function renderProfileBar() {
    const bar = $("#lib-profile-bar");
    bar.innerHTML = "";
    const profs = infoProfiles();
    const cur = profs.find((p) => p.id === lib.profile) || profs[0];
    bar.append(h("button", { type: "button", class: "icon-round", "aria-label": "More actions for this bench", "aria-haspopup": "true",
      onclick: (e) => openMenu(e.currentTarget, [
        ["Rename and describe…", () => openEditProfile(cur)],
        ["Levels and categories", () => openCard("meta")],
        ["Export JSON", () => $("#lib-export").click()],
        cur && !cur.default ? "-" : null,
        cur && !cur.default ? ["Delete bench…", () => deleteProfile(cur), "danger"] : null,
      ]) }, icon("more")));
    $("#lib-title").textContent = cur ? cur.name || cur.id : "Bench";
    const desc = $("#lib-profile-desc");
    desc.hidden = !(cur && (cur.description || cur.system_prompt));
    desc.innerHTML = "";
    if (cur && cur.description) desc.append(h("div", null, cur.description));
    if (cur && cur.system_prompt) desc.append(h("details", null, h("summary", null, "System prompt"), h("i", null, cur.system_prompt)));
  }
  function showLibTab() {
    const tab = lib.tab || "tasks";
    for (const b of $$("#lib-tabs button")) b.setAttribute("aria-pressed", b.dataset.tab === tab ? "true" : "false");
    for (const p of $$(".lib-panel")) p.hidden = p.dataset.panel !== tab;
  }
  // the Bench card's level strip: tap a level to fill it
  function renderBenchStrip() {
    const box = $("#bench-strip");
    box.innerHTML = "";
    const levels = libLevels();
    if (!levels.length) { box.append(h("span", { class: "muted" }, "No levels yet. Add them under Levels and categories.")); return; }
    for (const l of levels) {
      const n = lib.data.tasks.filter((t) => t.level === l).length;
      box.append(h("button", { type: "button", class: "day", title: (levelInfo(l).name || "Level " + l) + " · open to add tasks",
        onclick: () => { state.level = l; openCard("level"); } },
        h("span", { class: "lab" }, "L" + l), h("span", { class: "num" }, n), h("span", { class: "cnt" }, n === 1 ? "task" : "tasks")));
    }
  }
  async function deleteProfile(p) {
    if (!confirm(`Delete the bench “${p.name}” and its ${p.tasks} tasks? Its folder is moved to the profiles/.trash folder (move it back to restore). Saved runs keep their results.`)) return;
    const res = await libCall(() => api("/api/profiles/" + encodeURIComponent(p.id), { method: "DELETE" }));
    if (res) { lib.flash = `Deleted “${p.name}” (moved to ${res.moved_to}).`; await selectLibProfile("default"); setStack(["home", "benches"]); }
  }
  function openEditProfile(p) {
    const name = h("input", { type: "text", value: p.name || "" });
    const desc = h("textarea", { rows: 4 }); desc.value = p.description || "";
    const sys = h("textarea", { rows: 3, placeholder: "Optional, e.g. “You are a support agent for Acme. Answer briefly.”" }); sys.value = p.system_prompt || "";
    const err = h("div", { class: "form-error", role: "alert" });
    openDialog("Profile “" + (p.name || p.id) + "”", [
      fieldBox("Name", name),
      fieldBox("Description", desc, "What should the models be good at in this task set? The AI prompt uses this as its brief."),
      fieldBox("System prompt", sys, "Sent as the system message with every task of this profile, as in production. Runs record the prompt they used."),
      err,
    ], [
      h("button", { type: "button", onclick: () => $("#lib-dialog").close() }, "Cancel"),
      h("button", { type: "button", class: "primary", onclick: async () => {
        try {
          await api("/api/profiles/" + encodeURIComponent(p.id), { method: "PUT", headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ name: name.value, description: desc.value, system_prompt: sys.value }) });
          $("#lib-dialog").close(); await libraryChanged("Profile saved.");
        } catch (e) { err.textContent = e.message; }
      } }, "Save"),
    ]);
  }
  // ---- dialog helpers
  // kind "inspector" opens the sheet as a panel on the right, so the list behind stays in view
  function openDialog(title, body, foot, wide, kind) {
    const dlg = $("#lib-dialog");
    dlg.innerHTML = "";
    dlg.classList.toggle("wide", !!wide);
    if (dlg.open && dlg.classList.contains("inspector") !== (kind === "inspector")) dlg.close();
    dlg.classList.toggle("inspector", kind === "inspector");
    dlg.append(
      h("div", { class: "modal-head" }, h("h2", { id: "lib-dialog-title" }, title),
        h("button", { type: "button", class: "icon-btn", "aria-label": "Close", onclick: () => dlg.close() }, "✕")),
      h("div", { class: "modal-body" }, body),
      h("div", { class: "modal-foot" }, foot));
    if (!dlg.open) dlg.showModal();
    return dlg;
  }
  const fieldBox = (label, input, hint, cls) => h("label", { class: "field" + (cls ? " " + cls : "") }, h("span", null, label), input, hint ? h("span", { class: "muted small" }, hint) : null);
  // groupBox: like fieldBox, for radios or chips (a <label> must wrap only one control)
  const groupBox = (label, content, hint) => h("div", { class: "field", role: "group", "aria-label": label }, h("span", null, label), content, hint ? h("span", { class: "muted small" }, hint) : null);
  async function tryCheck(check, answer) {
    try { return await api(libURL("/api/library/check"), { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ check, answer }) }); }
    catch (e) { return { pass: false, reason: e.message }; }
  }
  function debounce(fn, ms) { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; }

  // ---- task editor
  // defaults: {level, category} for a new task (the Level card presets them)
  function openTaskEditor(task, asCopy, defaults) {
    const d = lib.data, ro = !d.writable;
    const isNew = !task || asCopy;
    const src = task ? JSON.parse(JSON.stringify(task)) : {
      id: "", level: (defaults && defaults.level) || Number(lib.level) || libLevels()[0] || 1,
      category: (defaults && defaults.category) || lib.cat || (d.categories[0] && d.categories[0].id) || "",
      prompt: "", check: { type: "equals", expected: "" }, gold: "", example: null };
    if (asCopy) src.id = src.id + "-copy";
    const used = task && !asCopy ? (d.usage || {})[task.id] || 0 : 0;

    const inp = (v, attrs) => h("input", Object.assign({ type: "text", value: v ?? "", disabled: ro, spellcheck: "false" }, attrs || {}));
    const area = (v, rows, attrs) => { const a = h("textarea", Object.assign({ rows, disabled: ro }, attrs || {})); a.value = v ?? ""; return a; };
    const f = {
      id: inp(src.id, { placeholder: "e.g. l05-math-2", required: true }),
      level: h("select", { disabled: ro }, Array.from({ length: d.max_level }, (_, i) => i + 1).map((l) =>
        h("option", { value: l, selected: l === src.level }, "Level " + l + (levelInfo(l).name ? " · " + levelInfo(l).name : "")))),
      category: h("select", { disabled: ro }, d.categories.map((c) => h("option", { value: c.id, selected: c.id === src.category }, (CAT_LABEL[c.id] || c.id) + " (" + c.id + ")"))),
      prompt: area(src.prompt, 4, { spellcheck: "true", placeholder: "The exact text sent to the model. End with a reply instruction, e.g. “Reply with only the number.”" }),
      type: h("select", { disabled: ro }, Object.entries(CHECK_TYPES).map(([k, v]) => h("option", { value: k, selected: k === src.check.type }, v))),
      expected: inp(src.check.expected),
      pattern: inp(src.check.pattern, { class: "mono" }),
      words: h("input", { type: "number", min: 1, value: src.check.words || 5, disabled: ro }),
      anyWord: inp((src.check.any_word || []).join(", "), { placeholder: "optional: rain, rainy, storm" }),
      keys: inp((src.check.keys || []).join(", "), { placeholder: "x, y" }),
      values: area(Object.entries(src.check.values || {}).map(([k, v]) => `${k} = ${v}`).join("\n"), 3, { class: "mono", placeholder: "optional, one per line: x = 3" }),
      oneOf: area((src.check.one_of || []).join("\n"), 3, { placeholder: "one accepted answer per line" }),
      number: inp(src.check.type === "numeric" ? src.check.expected : "", { placeholder: "e.g. 1250.50" }),
      tolerance: h("input", { type: "number", min: 0, step: "any", value: src.check.tolerance || 0, disabled: ro }),
      contains: area((src.check.contains || []).join("\n"), 3, { placeholder: "one required phrase per line" }),
      excludes: area((src.check.excludes || []).join("\n"), 2, { placeholder: "optional, one phrase per line" }),
      schema: area(src.check.schema ? JSON.stringify(src.check.schema, null, 2) : "", 6, { class: "mono",
        placeholder: '{"type": "object", "required": ["total"], "properties": {"total": {"type": "number"}}}' }),
      gold: area(src.gold, 2, { placeholder: "A known-correct answer; it must pass the check" }),
      exPrompt: area(src.example && src.example.prompt, 2, { placeholder: "A different item of the same kind" }),
      exAnswer: inp(src.example && src.example.answer, { placeholder: "Its correct answer" }),
      tryAnswer: inp("", { placeholder: "Type a reply to see how it is scored", disabled: false }),
    };
    const status = { gold: h("span", { class: "status" }), example: h("span", { class: "status" }), tryit: h("span", { class: "status" }) };
    const checkFields = {
      equals: fieldBox("Expected answer", f.expected, "Compared ignoring case, surrounding spaces, quotes and a trailing period."),
      regex: fieldBox("Pattern (Go regular expression)", f.pattern, "Anchor with ^ and $. Example: ^\\s*apple\\s*,\\s*banana\\s*$"),
      words: h("div", { class: "two-col" }, fieldBox("Exact word count", f.words), fieldBox("Must include one of", f.anyWord, "Comma-separated, case-insensitive")),
      json_keys: h("div", { class: "two-col" }, fieldBox("Required keys", f.keys, "Comma-separated"), fieldBox("Required values", f.values)),
      one_of: fieldBox("Accepted answers", f.oneOf, "The reply must equal one of these, compared like an exact answer."),
      numeric: h("div", { class: "two-col" }, fieldBox("Expected number", f.number, "The reply must hold exactly one number. 1,250.50, $ and units are fine."),
        fieldBox("Tolerance (±)", f.tolerance, "0 = exact")),
      contains: h("div", { class: "two-col" }, fieldBox("Required phrases", f.contains, "Every phrase must appear in the reply (case-insensitive)."),
        fieldBox("Not allowed", f.excludes, "None of these may appear in the reply.")),
      json_schema: fieldBox("Schema", f.schema, "Supported: type, properties, required, items, enum, const, additionalProperties, minItems, maxItems."),
    };
    const showCheckFields = () => { for (const [k, el] of Object.entries(checkFields)) el.hidden = k !== f.type.value; };
    showCheckFields();

    function readCheck() {
      const type = f.type.value, c = { type };
      if (type === "equals") c.expected = f.expected.value.trim();
      if (type === "one_of") c.one_of = splitLines(f.oneOf.value);
      if (type === "numeric") { c.expected = f.number.value.trim(); const t = Number(f.tolerance.value); if (t > 0) c.tolerance = t; }
      if (type === "contains") { c.contains = splitLines(f.contains.value); const no = splitLines(f.excludes.value); if (no.length) c.excludes = no; }
      if (type === "json_schema") { try { c.schema = JSON.parse(f.schema.value || "null"); } catch (e) { c.schema = f.schema.value; } }
      if (type === "regex") c.pattern = f.pattern.value.trim();
      if (type === "words") { c.words = Number(f.words.value) || 0; const any = splitList(f.anyWord.value); if (any.length) c.any_word = any; }
      if (type === "json_keys") {
        c.keys = splitList(f.keys.value);
        const vals = {};
        for (const line of f.values.value.split("\n")) {
          const m = line.match(/^\s*([^=:]+?)\s*[=:]\s*(.*?)\s*$/);
          if (m && m[1]) vals[m[1]] = m[2];
        }
        if (Object.keys(vals).length) c.values = vals;
      }
      return c;
    }
    function readTask() {
      const t = { id: f.id.value.trim(), level: Number(f.level.value), category: f.category.value, prompt: f.prompt.value.trim(),
        check: readCheck(), gold: f.gold.value.trim() };
      if (f.exPrompt.value.trim() || f.exAnswer.value.trim()) t.example = { prompt: f.exPrompt.value.trim(), answer: f.exAnswer.value.trim() };
      return t;
    }
    const setStatus = (el, ok, text) => { el.className = "status " + (ok == null ? "muted" : ok ? "ok" : "bad"); el.textContent = text; };
    const recheck = debounce(async () => {
      const c = readCheck();
      const gold = f.gold.value.trim();
      if (!gold) setStatus(status.gold, null, "");
      else { const r = await tryCheck(c, gold); setStatus(status.gold, r.pass, r.pass ? "✓ passes the check" : "✗ fails the check: " + r.reason); }
      const ex = f.exAnswer.value.trim();
      if (!ex) setStatus(status.example, null, f.exPrompt.value.trim() ? "" : "No example: runs with the “worked example” prompt will fail on this task.");
      else { const r = await tryCheck(c, ex); setStatus(status.example, r.pass ? false : true, r.pass ? "⚠ this answer also passes the real check, so the example gives the answer away" : "✓ different from the real answer"); }
      const tr = f.tryAnswer.value;
      if (!tr.trim()) setStatus(status.tryit, null, "");
      else { const r = await tryCheck(c, tr); setStatus(status.tryit, r.pass, r.pass ? "✓ would pass" : "✗ would fail: " + r.reason); }
    }, 250);
    const err = h("div", { class: "form-error", role: "alert" });

    const body = [
      used ? h("div", { class: "note small warn-note" }, `Used by ${used} saved run${used > 1 ? "s" : ""}. Changing the prompt or check of an existing id mixes old and new results in the dashboard; to change the task itself, use “Save as new” instead.`) : null,
      h("div", { class: "three-col" }, fieldBox("ID", f.id, "Letters, digits, . _ -"), fieldBox("Level", f.level), fieldBox("Category", f.category)),
      fieldBox("Prompt", f.prompt),
      h("div", { class: "check-box" },
        fieldBox("Check type", f.type),
        Object.values(checkFields),
        fieldBox("Gold answer", f.gold), status.gold),
      h("details", { class: "fold", open: !!src.example || isNew }, h("summary", null, "Worked example (for the “with worked example” prompt)"),
        h("div", { class: "fold-body" }, fieldBox("Example prompt", f.exPrompt), fieldBox("Example answer", f.exAnswer), status.example)),
      h("div", { class: "try-box" }, fieldBox("Try an answer", f.tryAnswer), status.tryit),
      err,
    ];
    const close = () => $("#lib-dialog").close();
    async function save(asNew) {
      err.textContent = "";
      const t = readTask();
      if (asNew && task && t.id === task.id) { err.textContent = "Give the new task a different id."; f.id.focus(); return; }
      try {
        const editing = task && !asCopy && !asNew;
        const res = await api(libURL(editing ? "/api/library/tasks/" + encodeURIComponent(task.id) : "/api/library/tasks"), {
          method: editing ? "PUT" : "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(t) });
        close();
        await libraryChanged(`Saved ${t.id}.` + (res.warnings && res.warnings.length ? " Note: " + res.warnings.join(" ") : ""));
      } catch (e) { err.textContent = e.message; }
    }
    const foot = ro ? [h("button", { type: "button", onclick: close }, "Close")] : [
      task && !asCopy ? h("button", { type: "button", class: "danger", style: "margin-right:auto", onclick: async () => {
        if (!confirm(`Delete task ${task.id}?` + (used ? ` It appears in ${used} saved run(s); their results stay, but the task can no longer be resumed or re-run.` : ""))) return;
        try { await api(libURL("/api/library/tasks/" + encodeURIComponent(task.id)), { method: "DELETE" }); close(); await libraryChanged(`Deleted ${task.id}.`); }
        catch (e) { err.textContent = e.message; }
      } }, "Delete") : null,
      task && !asCopy ? h("button", { type: "button", title: "Open a copy with a new id", onclick: () => openTaskEditor(readTask(), true) }, "Duplicate") : null,
      h("button", { type: "button", onclick: close }, "Cancel"),
      task && !asCopy && used ? h("button", { type: "button", onclick: () => save(true), title: "Keep the old task and save this as a new one (change the id first)" }, "Save as new") : null,
      h("button", { type: "button", class: "primary", onclick: () => save(false) }, isNew ? "Add task" : "Save"),
    ];
    const dlg = openDialog(isNew ? (asCopy ? "Copy of " + task.id : "New task") : "Edit " + task.id, body, foot);
    dlg.oninput = recheck;
    f.type.onchange = () => { showCheckFields(); recheck(); };
    recheck();
    setTimeout(() => (isNew ? f.id : f.prompt).focus(), 30);
  }

  // ---- Add tasks: ① brief → ② copy the prompt → ③ paste the reply → ④ check and import
  // One sheet for drafting with an AI assistant and for importing a file. Step 4 previews with
  // skip_invalid (merge mode), so rejected tasks and the counts for the rest show together.
  // opts: {level} when opened for one level from the Level card
  function openAddTasks(startStep, prefill, opts) {
    opts = opts || {};
    const d = lib.data;
    if (!d) return;
    const setName = profileLabel(lib.profile) + (opts.level ? `, level ${opts.level}` : "");
    const st = { step: startStep || 1, report: null, ok: false, checkedFor: null, error: "" };

    // ① brief: today's Prompt for AI options
    const levels = new Set([opts.level || Number(lib.level) || libLevels()[0] || 1]);
    const cats = new Set(lib.cat ? [lib.cat] : d.categories.map((c) => c.id));
    const count = h("input", { type: "number", min: 1, max: 200, value: 10 });
    const prefix = h("input", { type: "text", value: "ai", spellcheck: "false" });
    const newCat = h("input", { type: "text", placeholder: "optional, e.g. “translating short phrases”" });
    const notes = h("textarea", { rows: 2, placeholder: "optional, e.g. “use realistic office data”, “numbers up to 1,000”" });
    const lvBox = h("div", { class: "chips" }), catBox = h("div", { class: "chips" });
    const chips = () => {
      lvBox.innerHTML = ""; catBox.innerHTML = "";
      for (let l = 1; l <= d.max_level; l++) lvBox.append(h("button", { type: "button", class: "chip", "aria-pressed": levels.has(l) ? "true" : "false",
        onclick: () => { levels.has(l) ? levels.delete(l) : levels.add(l); chips(); } }, "L" + l));
      for (const c of d.categories) catBox.append(h("button", { type: "button", class: "chip", "aria-pressed": cats.has(c.id) ? "true" : "false",
        onclick: () => { cats.has(c.id) ? cats.delete(c.id) : cats.add(c.id); chips(); } }, CAT_LABEL[c.id] || c.id));
    };
    chips();
    // ② the prompt
    const outText = h("textarea", { rows: 14, class: "mono", readonly: true, spellcheck: "false" });
    const copyState = h("span", { class: "muted small" });
    const copy = async () => {
      try { await navigator.clipboard.writeText(outText.value); copyState.textContent = "Copied ✓"; }
      catch (e) { outText.select(); document.execCommand("copy"); copyState.textContent = "Copied ✓"; }
    };
    // ③ the reply
    const text = h("textarea", { rows: 12, class: "mono", spellcheck: "false",
      placeholder: 'Paste the assistant’s whole reply. Code fences and surrounding text are fine; so is an exported task file ({"tasks": [...]}) or a [...] array of tasks.' });
    text.value = prefill || "";
    const file = h("input", { type: "file", accept: ".json,.txt,.md,application/json", onchange: async (e) => {
      const fl = e.target.files[0]; if (fl) { text.value = await fl.text(); show(4); }
    } });
    const mode = h("div", { class: "radio-list" },
      h("label", { class: "check" }, h("input", { type: "radio", name: "imp-mode", value: "merge", checked: true }), "Merge: add new ids, update existing ones"),
      h("label", { class: "check" }, h("input", { type: "radio", name: "imp-mode", value: "replace" }), "Replace: the task set becomes exactly this file"));
    const modeVal = () => $('input[name="imp-mode"]:checked', mode).value;
    const level = h("select", null, h("option", { value: "" }, "— must be set on each task —"),
      Array.from({ length: d.max_level }, (_, i) => h("option", { value: i + 1 }, "Level " + (i + 1))));
    if (opts.level) level.value = String(opts.level);
    // ④ the check
    const out = h("div", { class: "import-report" });
    const leave = h("input", { type: "checkbox", class: "switch", checked: true, onchange: () => render() });
    const key = () => text.value + "|" + modeVal() + "|" + level.value;

    const names = ["Brief", "Copy prompt", "Paste reply", "Check and import"];
    const reachable = (n) => n === 1 || (n === 2 ? !!outText.value : n === 3 ? true : !!text.value.trim());
    // a step counts as done only if it was actually used (importing a file skips ① and ②)
    const done = (n) => n < st.step && (n <= 2 ? !!outText.value : true);
    const stepper = () => h("div", { class: "stepper", role: "list" }, names.map((name, i) => [
      i ? h("span", { class: "step-sep", "aria-hidden": "true" }) : null,
      h("button", { type: "button", role: "listitem", class: "step " + (i + 1 === st.step ? "current" : done(i + 1) ? "done" : ""),
        "aria-current": i + 1 === st.step ? "step" : null, disabled: !reachable(i + 1), onclick: () => show(i + 1) },
        h("span", { class: "n" }, done(i + 1) ? "✓" : String(i + 1)), name)]));
    const cancel = () => h("button", { type: "button", onclick: () => $("#lib-dialog").close() }, "Cancel");
    const back = (n) => h("button", { type: "button", onclick: () => show(n) }, "Back");

    async function generate() {
      if (!levels.size || (d.categories.length && !cats.size)) { alert("Pick at least one level and one category."); return; }
      const j = await libCall(() => api(libURL("/api/library/ai-prompt"), { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ count: Number(count.value) || 10, levels: [...levels].sort((a, b) => a - b), categories: d.categories.map((c) => c.id).filter((c) => cats.has(c)),
          new_category: newCat.value, notes: notes.value, id_prefix: prefix.value }) }));
      if (!j) return;
      outText.value = j.prompt;
      copyState.textContent = "";
      show(2);
      copy(); // most people paste it straight away
    }
    async function pasteClipboard() {
      let txt = "";
      try { txt = await navigator.clipboard.readText(); } catch (e) { /* permission denied: paste by hand */ }
      if (txt && /[[{]/.test(txt)) { text.value = txt; show(4); } else text.focus();
    }
    async function check() {
      st.report = null; st.ok = false; st.error = "";
      out.innerHTML = "";
      out.append(h("div", { class: "muted" }, "Checking every task…"));
      const m = modeVal();
      const q = `mode=${m}` + (level.value ? `&level=${level.value}` : "") + (m === "merge" ? "&skip_invalid=1" : "") + "&dry_run=1";
      let j = {}, ok = false;
      try {
        const res = await fetch(libURL("/api/library/import?" + q), { method: "POST", body: text.value });
        ok = res.ok;
        try { j = await res.json(); } catch (e) { /* not JSON */ }
      } catch (e) { j = { error: e.message }; }
      st.report = j.report || null; st.ok = ok && !!j.report; st.error = j.error || ""; st.checkedFor = key();
      render();
    }
    function report() {
      out.innerHTML = "";
      const r = st.report;
      if (!r) {
        out.append(h("div", { class: "reject" }, h("div", null, h("b", { style: "font-family:inherit" }, "The reply couldn’t be read")), h("div", { class: "why" }, st.error || "Import failed.")));
        return;
      }
      const rejected = r.errors || [];
      if (rejected.length) out.append(h("div", { class: "pop-label" }, `${rejected.length} rejected: ${rejected.length === 1 ? "it fails" : "they fail"} the import checks`),
        h("div", { class: "reject-list" }, rejected.map((e) => h("div", { class: "reject" },
          h("div", null, e.index >= 0 ? `#${e.index + 1} ` : "", h("b", null, e.id || (e.index >= 0 ? "(no id)" : "file"))),
          h("div", { class: "why" }, e.message)))));
      const stat = (n, label, cls) => h("div", { class: "kpi mini-kpi" + (cls ? " " + cls : "") }, h("div", { class: "k-value" }, n), h("div", { class: "k-label" }, label));
      if (st.ok) {
        out.append(h("div", { class: "kpis" },
          stat(r.received, "tasks in the reply"),
          stat(r.added.length, "would be added", r.added.length ? "ok" : ""),
          stat(r.updated.length, "would be updated", r.updated.length ? "warn" : ""),
          stat(r.unchanged, "unchanged"),
          r.skipped ? stat(r.skipped, "rejected", "bad") : null,
          r.mode === "replace" ? stat(r.removed.length, "would be deleted", r.removed.length ? "bad" : "") : null));
        if (r.skipped) out.append(h("label", { class: "leave-out" }, leave, `Leave out the ${r.skipped} rejected task${r.skipped === 1 ? "" : "s"} and import the rest`));
      } else if (rejected.length) {
        out.append(h("p", { class: "bad small", style: "margin:0" }, r.mode === "replace"
          ? "Replace needs every task to pass. Fix these (or ask the AI to), or switch to Merge to leave them out."
          : "Nothing in the reply can be imported. Fix these problems (or ask the AI to) and check again."));
      }
      const list = (title, items, cls) => items && items.length ? h("details", { class: "fold", open: items.length <= 12 },
        h("summary", { class: cls || "" }, `${title} (${items.length})`), h("ul", { class: "issue-list" }, items.slice(0, 300).map((x) => h("li", null, x)))) : null;
      out.append(...[
        list("New categories", r.new_categories),
        list("New levels", (r.new_levels || []).map((l) => "Level " + l)),
        r.system_prompt_changed ? h("div", { class: "note small" }, "The reply also replaces the bench's system prompt.") : null,
        list("Will overwrite these existing tasks", r.updated),
        list("Will delete", r.mode === "replace" ? r.removed : [], "bad"),
        list("Warnings", r.warnings)].filter(Boolean));
    }
    async function doImport() {
      const m = modeVal();
      if (m === "replace" && !confirm("Replace the whole task set with this file? Tasks not in the file are deleted.")) return;
      const skip = m === "merge" && st.report && st.report.skipped > 0;
      const q = `mode=${m}` + (level.value ? `&level=${level.value}` : "") + (skip ? "&skip_invalid=1" : "");
      const res = await fetch(libURL("/api/library/import?" + q), { method: "POST", body: text.value });
      let j = {};
      try { j = await res.json(); } catch (e) { /* not JSON */ }
      if (!res.ok || !j.report) { st.report = j.report || null; st.ok = false; st.error = j.error || "Import failed."; render(); return; }
      $("#lib-dialog").close();
      const r = j.report;
      await libraryChanged(`Imported: ${r.added.length} added, ${r.updated.length} updated, ${r.unchanged} unchanged` +
        (r.removed.length ? `, ${r.removed.length} deleted` : "") + (r.skipped ? `, ${r.skipped} left out` : "") +
        (r.system_prompt_changed ? ", system prompt updated" : "") + ".");
    }

    function show(n) {
      st.step = n;
      render();
      if (n === 4 && st.checkedFor !== key()) check();
    }
    function render() {
      let body, foot;
      if (st.step === 1) {
        body = [
          h("p", { class: "sub", style: "margin:0" }, `Builds instructions that teach an assistant this app's task format, check types and rules, with two of your tasks as examples. Its brief is the task set's description.`),
          h("div", { class: "two-col" }, fieldBox("How many tasks", count), fieldBox("Id prefix", prefix, "New ids start with this, so they never clash")),
          groupBox("Levels", lvBox),
          d.categories.length ? groupBox("Categories", catBox)
            : h("p", { class: "note small", style: "margin:0" }, "This task set has no categories yet, so the assistant will propose them from its description."),
          fieldBox("Also invent a new category for", newCat),
          fieldBox("Extra instructions", notes),
        ];
        foot = [cancel(), h("button", { type: "button", disabled: !d.writable, onclick: () => show(3) }, "I already have a reply"),
          h("button", { type: "button", class: "primary", onclick: generate }, "Write the prompt →")];
      } else if (st.step === 2) {
        body = [
          h("div", { class: "actions" }, h("b", null, "Prompt"), copyState),
          outText,
          h("ol", { class: "steps small" },
            h("li", null, "Paste the prompt into Claude or any assistant. Use synthetic or anonymised data."),
            h("li", null, "Copy its whole reply. Code fences and surrounding text are fine."),
            h("li", null, "Come back here and paste it. Every task is checked before anything changes."))];
        foot = [back(1), h("button", { type: "button", onclick: copy }, "Copy prompt"),
          h("button", { type: "button", class: "primary", disabled: !d.writable, onclick: () => show(3) }, "Next: paste the reply →")];
      } else if (st.step === 3) {
        body = [
          h("div", { class: "drop-hint" }, "Paste below, ", h("button", { type: "button", class: "btn-quiet", onclick: pasteClipboard }, "paste from the clipboard"), ", choose a file ", file, ", or drop a file on the window."),
          text,
          h("div", { class: "two-col" }, groupBox("Mode", mode), fieldBox("Level for tasks without one", level))];
        foot = [outText.value ? back(2) : back(1), cancel(),
          h("button", { type: "button", class: "primary", onclick: () => { if (!text.value.trim()) { text.focus(); return; } show(4); } }, "Check →")];
      } else {
        report();
        const r = st.report;
        const current = st.checkedFor === key();
        const n = r && st.ok ? r.added.length + r.updated.length + r.removed.length + (r.new_categories || []).length + (r.system_prompt_changed ? 1 : 0) : 0;
        const blocked = !!(r && r.skipped && !leave.checked);
        const nt = r && st.ok ? r.added.length + r.updated.length : 0;
        const label = r && st.ok ? (nt || !r.system_prompt_changed ? `Import ${nt} task${nt === 1 ? "" : "s"}` : "Update the system prompt") + (nt && r.system_prompt_changed ? " and the system prompt" : "") : "Import";
        foot = [back(3), cancel(),
          h("button", { type: "button", class: "primary", disabled: !current || !st.ok || !d.writable || !n || blocked, title: blocked ? "Tick “Leave out” to import the rest" : null, onclick: doImport }, label)];
        body = [out];
      }
      const dlg = openDialog("Add tasks to " + setName, [stepper(), ...body], foot, true);
      setTimeout(() => {
        const focus = st.step === 1 ? count : st.step === 3 ? text : null;
        if (focus && dlg.contains(focus) && document.activeElement !== focus) focus.focus();
      }, 30);
    }
    text.oninput = () => { st.checkedFor = null; };
    mode.onchange = () => { st.checkedFor = null; };
    level.onchange = () => { st.checkedFor = null; };
    show(st.step);
  }
  // Refine bench: a prompt that has an assistant review the wrong answers of the selected runs against the
  // bench (system prompt, prompts, checks, gold) and reply with fixes; the reply goes through the usual import
  async function openRefine() {
    const prof = state.filters.profile;
    if (!MODEL || !prof || prof === "__all") { toast("Choose one bench in View options first: a refine prompt reviews one bench."); return; }
    const strip = (id) => (prof !== "default" && id.startsWith(prof + "/") ? id.slice(prof.length + 1) : id);
    // what the view shows (filters, excluded models), answers only: errors and cut-off answers say nothing about the bench
    const rows = filtered(MODEL).filter((r) => r.profile === prof && !r.skipped && !r.error);
    const stats = {}, answers = [];
    for (const r of rows) {
      const id = strip(r.task_id);
      const s = (stats[id] = stats[id] || { answered: 0, passed: 0 });
      s.answered++;
      if (r.pass) s.passed++;
      else answers.push({ task_id: id, model: r.model, mode: r.mode, variant: r.variant, response: String(r.response || "").slice(0, 1500), reason: r.reason || "" });
    }
    const failedTasks = new Set(answers.map((a) => a.task_id)).size;
    const name = profileLabel(prof);
    const notes = h("textarea", { rows: 2, placeholder: "optional, e.g. “I think the date rules are unclear”, “keep scam checks strict”" });
    const out = h("textarea", { rows: 14, class: "mono", readonly: true, spellcheck: "false" });
    const copied = h("span", { class: "muted small" });
    const body = {
      runs: MODEL.runs.map((r) => r.name || r.id), models: [...new Set(rows.map((r) => r.model))],
      answers, stats,
    };
    async function build() {
      copied.textContent = "";
      try {
        out.value = (await api(`/api/library/refine-prompt?profile=${encodeURIComponent(prof)}`,
          { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(Object.assign({ notes: notes.value }, body)) })).prompt;
      } catch (e) { out.value = ""; copied.textContent = "Could not build the prompt: " + e.message; }
    }
    async function copy() {
      if (!out.value) await build();
      try { await navigator.clipboard.writeText(out.value); copied.textContent = "Copied ✓"; }
      catch (e) { out.select(); document.execCommand("copy"); copied.textContent = "Copied ✓"; }
    }
    async function paste() {
      setLibProfile(prof);
      try { await loadLibrary(); } catch (e) { toast("Could not open the bench: " + e.message); return; }
      openImport();
    }
    notes.onchange = build;
    openDialog("Refine " + name, h("div", { class: "tiles" },
      h("p", { class: "sub", style: "margin:0" }, answers.length
        ? `${answers.length} wrong answer${answers.length === 1 ? "" : "s"} on ${failedTasks} of ${Object.keys(stats).length} tasks, from the runs and filters in view. ` +
          "The prompt gives an assistant the bench's system prompt, each failed task with its check and gold answer, and the wrong answers, " +
          "and asks it to tell model mistakes from bench mistakes and fix only the bench's. Answers cut off by the token cap and request errors are left out."
        : "No wrong answers in view: nothing to review."),
      h("label", { class: "field" }, h("span", null, "Your notes for the reviewer ", h("span", { class: "muted" }, "(optional)")), notes),
      out,
      h("ol", { class: "steps small" },
        h("li", null, "Paste the prompt into Claude, ChatGPT or any assistant."),
        h("li", null, "It replies with a review and one JSON block: only the tasks it changed, and the system prompt if it changed it."),
        h("li", null, "Paste the whole reply: every task is checked, and you see what changes, before anything is saved."))),
      [copied, h("button", { type: "button", onclick: copy, disabled: !answers.length }, "Copy prompt"),
        h("button", { type: "button", class: "primary", onclick: paste }, "Paste the reply →")], true);
    if (answers.length) { await build(); copy(); }
  }
  const openAIPrompt = () => openAddTasks(1);
  const openImport = (prefill) => openAddTasks(prefill ? 4 : 3, prefill);

  function wireLibrary() {
    $("#lib-new").onclick = () => openTaskEditor(null);
    $("#lib-import").onclick = () => openImport("");
    $("#lib-ai").onclick = openAIPrompt;
    $("#lib-export").onclick = () => {
      const filtered = lib.level || lib.cat;
      let url = libURL("/api/library/export");
      if (filtered && confirm(`Export only the tasks matching the level/category filter? Cancel exports all ${lib.data.tasks.length} tasks.`)) {
        url += "&" + [lib.level ? "levels=" + lib.level : "", lib.cat ? "categories=" + encodeURIComponent(lib.cat) : ""].filter(Boolean).join("&");
      }
      location.href = url;
    };
    $("#lib-q").oninput = (e) => { lib.q = e.target.value; renderLibTable(); };
    $("#lib-level").onchange = (e) => { lib.level = e.target.value; renderLibTable(); };
    $("#lib-cat").onchange = (e) => { lib.cat = e.target.value; renderLibTable(); };
    $("#lib-type").onchange = (e) => { lib.type = e.target.value; renderLibTable(); };
    $("#lib-clear").onclick = () => { lib.q = lib.level = lib.cat = lib.type = ""; renderLibFilters(); renderLibTable(); };
    for (const b of $$("#lib-tabs button")) b.onclick = () => { lib.tab = b.dataset.tab; showLibTab(); };
    $("#lib-run").onclick = () => {
      runForm.profiles = new Set([lib.profile]); store.set("runProfiles", [...runForm.profiles]);
      runForm.allLevels = true; syncRunLevels(); openCard("run");
    };
    $("#lib-meta").onclick = () => openCard("meta");
  }

  // ---------------------------------------------------------------- cards: one job each, in a stack
  // Opening a card pushes it; the card underneath peeks out above it. Back (or Esc) pops it. "Done"
  // buttons jump to a named stack with setStack. Every card has a route, so a refresh lands on it.
  const CARD = {
    home: { label: "Home", tab: "home" },
    benches: { label: "Benches", tab: "benches" },
    newbench: { label: "New bench", tab: "benches" },
    bench: { label: () => profileLabel(lib.profile), tab: "benches" },
    level: { label: () => "Level " + state.level, tab: "benches" },
    meta: { label: "Levels and categories", tab: "benches" },
    run: { label: "Run setup", tab: "main" },
    running: { label: "Running", tab: "main" },
    runs: { label: "Runs", tab: "runs" },
    custom: { label: "Custom view", tab: "runs" },
    models: { label: "Choose models", tab: "runs" },
    result: { label: "Result", tab: "runs" },
    more: { label: "More", tab: "more" },
    newapp: { label: () => (na.edit ? "Describe" : "New app"), tab: "home" },
    across: { label: "Models across apps", tab: "home" },
    tool: { label: "Test a tool", tab: "home" },
  };
  const STATIC_CARDS = ["home", "runs", "custom", "models", "result", "more"]; // a report has no server: no benches, no runs
  const STACK = [];
  function top() { return STACK[STACK.length - 1] || "home"; }
  const cardEl = (id) => document.querySelector(`.cv[data-card="${id}"]`);
  const cardLabel = (id) => { const l = CARD[id].label; return typeof l === "function" ? l() : l; };

  function openCard(id) {
    if (STATIC && !STATIC_CARDS.includes(id)) return;
    const i = STACK.indexOf(id);
    if (i >= 0) STACK.splice(i + 1); else STACK.push(id);
    showStack(false);
  }
  function setStack(ids) {
    STACK.splice(0, STACK.length, ...ids.filter((id) => !STATIC || STATIC_CARDS.includes(id)));
    if (!STACK.length) STACK.push("home");
    showStack(false);
  }
  function back() {
    if (STACK.length > 1) { STACK.pop(); showStack(true); }
  }
  function showStack(goingBack) {
    closePop();
    hideTip();
    const id = top();
    const before = (document.querySelector(".cv.active") || {}).dataset;
    for (const el of $$(".cv")) {
      const k = STACK.lastIndexOf(el.dataset.card);
      const depth = k < 0 ? -1 : STACK.length - 1 - k;
      el.hidden = depth < 0 || depth > 2;
      el.classList.toggle("active", depth === 0);
      el.classList.toggle("behind-1", depth === 1);
      el.classList.toggle("behind-2", depth === 2);
      el.inert = depth > 0; // only the top card takes input
    }
    const el = cardEl(id);
    $("#deck").dataset.size = el.dataset.size || "regular"; // the cards behind take the top card's size
    if (!before || before.card !== id) {
      el.classList.remove("enter", "enter-back");
      void el.offsetWidth; // restart the animation
      el.classList.add(goingBack ? "enter-back" : "enter");
    }
    const parent = STACK[STACK.length - 2];
    for (const b of $$(".cv-back", el)) {
      b.hidden = !parent;
      if (parent) b.querySelector(".cv-back-label").textContent = cardLabel(parent);
    }
    el.querySelector(".cv-foot").append($("#dock")); // the dock lives in the top card
    renderCard(id);
    renderDock();
    renderStageHud();
    el.querySelector(".cv-body").scrollTop = goingBack ? el.querySelector(".cv-body").scrollTop : 0;
    if (!goingBack || !el.contains(document.activeElement)) el.focus({ preventScroll: true });
    try { history.replaceState(null, "", "#" + routeOf(id)); } catch (e) { /* some browsers refuse on file URLs */ }
  }
  function renderCard(id) {
    const f = {
      home: renderHome, benches: renderBenches, newbench: renderNewBench, bench: renderBenchCard, level: renderLevel,
      meta: () => (lib.data ? Promise.resolve() : loadLibrary()).then(() => { renderLibLevels(); renderLibCats(); }).catch((e) => toast(e.message)),
      run: renderRunCard, running: renderProgress, runs: renderRuns, custom: renderCustom, models: renderModelsCard, result: renderDashboard, more: renderMore,
      newapp: renderNewApp, across: renderAcross, tool: renderTool,
    }[id];
    if (f) f();
  }
  function routeOf(id) {
    const b = "bench/" + encodeURIComponent(lib.profile);
    return { bench: b, level: `${b}/level/${state.level}`, meta: `${b}/meta`, newbench: "benches/new", runs: "results",
      custom: "results/custom", models: "results/models", result: "result/" + state.screen,
      newapp: na.edit ? "app/" + encodeURIComponent(na.edit) : "apps/new", tool: tl.id ? "tool/" + encodeURIComponent(tl.id) : "tools/paste" }[id] || id;
  }
  // go: a route (the hash) → a whole stack. Old links (#dashboard, #runs, #history, #tasks, #results/<tab>) still work.
  function go(route) {
    route = String(route || "").replace(/^#/, "");
    const [a, b, c, d] = route.split("/").map((p) => { try { return decodeURIComponent(p); } catch (e) { return p; } });
    const screen = (s) => { if (SCREENS.some((x) => x.id === s)) { state.screen = s; store.set("screen", s); } };
    let ids = ["home"];
    if (a === "benches") ids = b === "new" ? ["home", "benches", "newbench"] : ["home", "benches"];
    else if (a === "bench" || a === "tasks") {
      if (b) setLibProfile(b);
      ids = ["home", "benches", "bench"];
      if (c === "level") { state.level = Number(d) || 1; ids.push("level"); } else if (c === "meta") ids.push("meta");
    } else if (a === "run") ids = ["home", "run"];
    else if (a === "running") ids = ["home", "running"];
    else if (a === "results" && b === "custom") ids = ["home", "runs", "custom"];
    else if (a === "results" && b === "models") ids = ["home", "runs", "custom", "models"];
    else if (a === "results" && b) { screen(b); ids = ["home", "runs", "result"]; }
    else if (a === "results" || a === "runs" || a === "history") ids = ["home", "runs"];
    else if (a === "result" || a === "dashboard") { screen(b); ids = ["home", "runs", "result"]; }
    else if (a === "more") ids = ["home", "more"];
    else if (a === "across") ids = ["home", "across"];
    else if (a === "tools" && b === "paste") { resetTool(); ids = ["home", "tool"]; }
    else if (a === "tool" && b && toolOf(b)) { resetTool(b); ids = ["home", "tool"]; }
    else if (a === "apps" && b === "new") { na.edit = null; fillApp(); ids = ["home", "newapp"]; }
    else if (a === "app" && b && profileById(b)) { na.edit = b; fillApp(); ids = ["home", "newapp"]; }
    setStack(ids);
  }
  function setLibProfile(id) {
    if (!id || id === lib.profile) return;
    lib.profile = id; store.set("libProfile", id);
    lib.q = lib.level = lib.cat = lib.type = ""; lib.data = null;
  }

  // ---- the dock: Home · Benches · ＋ · Results · More. ＋ starts a run, shows one in progress, or becomes Start.
  function ring(p) {
    const c = 2 * Math.PI * 9;
    const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    s.setAttribute("viewBox", "0 0 22 22"); s.setAttribute("class", "ring"); s.setAttribute("aria-hidden", "true");
    s.innerHTML = `<circle class="track" cx="11" cy="11" r="9"/><circle class="bar" cx="11" cy="11" r="9" stroke-dasharray="${c.toFixed(2)}" stroke-dashoffset="${(c * (1 - p)).toFixed(2)}"/>`;
    return s;
  }
  function renderDock() {
    const dock = $("#dock"), id = top(), tab = (CARD[id] || CARD.home).tab;
    for (const b of $$("[data-tab]", dock)) {
      b.classList.toggle("on", b.dataset.tab === tab);
      if (b.dataset.tab === tab) b.setAttribute("aria-current", "page"); else b.removeAttribute("aria-current");
    }
    const main = $("#dock-main");
    main.innerHTML = "";
    if (STATIC) { main.hidden = true; return; }
    // on a card with one main action, the centre button is that action
    if (id === "run") {
      main.dataset.mode = "start";
      main.append(icon("play"), h("span", null, "Start"), h("kbd", null, "⌘↩"));
      main.setAttribute("aria-label", "Start the run");
      main.disabled = !!(state.active && !state.active.id);
    } else if (id === "newapp") {
      main.dataset.mode = "app";
      main.append(icon("check"), h("span", null, na.edit ? "Save" : "Create"));
      main.setAttribute("aria-label", na.edit ? "Save the app" : "Create the app");
      main.disabled = !(state.info && state.info.profiles_enabled);
    } else if (id === "newbench") {
      main.dataset.mode = "create";
      main.append(icon("check"), h("span", null, "Create"));
      main.setAttribute("aria-label", "Create the bench");
      main.disabled = !(state.info && state.info.profiles_enabled);
    } else if (state.active) {
      const a = state.active;
      main.dataset.mode = "running";
      main.append(ring(a.total ? (a.done || 0) / a.total : 0), h("span", null, `${a.done || 0}/${a.total || 0}`));
      main.setAttribute("aria-label", "Open the running benchmark");
      main.disabled = false;
    } else {
      main.dataset.mode = "new";
      main.append(icon("plus"), h("span", null, "Run"));
      main.setAttribute("aria-label", "Run a bench");
      main.disabled = false;
    }
    main.title = main.getAttribute("aria-label");
  }

  // ---- tile: the reference's list row
  // o: {icon | mono, monoColor, title, sub, end: [big, small] | node, onclick, menu, check, star: {on, onclick}, disabled}
  function tile(o) {
    const click = o.onclick && !o.disabled;
    const el = h("div", { class: "tile" + (click ? " click" : "") + (o.disabled ? " disabled" : ""), role: click ? "button" : null, tabindex: click ? "0" : null,
      "aria-pressed": o.check != null ? (o.check ? "true" : "false") : null });
    if (o.check != null) el.append(h("span", { class: "tile-check" + (o.check ? " on" : ""), "aria-hidden": "true" }, o.check ? "✓" : ""));
    if (o.ring) {
      // the pass rate as a ring: says more than initials did
      const rate = Math.max(0, Math.min(1, o.ring.rate || 0)), C = 2 * Math.PI * 15;
      const ic = h("span", { class: "ic rate-ring", "aria-hidden": "true" });
      ic.innerHTML = `<svg viewBox="0 0 36 36"><circle cx="18" cy="18" r="15" class="ring-track"/><circle cx="18" cy="18" r="15" class="ring-fill"` +
        ` style="stroke-dasharray:${(rate * C).toFixed(1)} ${C.toFixed(1)}${o.ring.color ? ";stroke:" + o.ring.color : ""}"/></svg>`;
      el.append(ic);
    } else if (o.icon || o.mono != null) {
      const ic = h("span", { class: "ic", "aria-hidden": "true", style: o.monoColor ? `background:${o.monoColor};color:#fff` : null });
      if (o.icon) ic.append(icon(o.icon)); else ic.textContent = o.mono;
      el.append(ic);
    }
    el.append(h("div", { class: "t-main" }, h("div", { class: "t-title" }, o.title), o.sub ? h("div", { class: "t-sub" }, o.sub) : null));
    if (o.end) el.append(Array.isArray(o.end) ? h("div", { class: "t-end" }, h("span", { class: "t-big" }, o.end[0]), o.end[1] ? h("span", { class: "t-small" }, o.end[1]) : null) : o.end);
    if (o.star) el.append(h("button", { type: "button", class: "star" + (o.star.on ? " on" : ""), "aria-pressed": o.star.on ? "true" : "false",
      "aria-label": "Compare in colour", title: "Compare in colour (up to 6)", onclick: (e) => { e.stopPropagation(); o.star.onclick(); } }, o.star.on ? "★" : "☆"));
    if (o.menu) el.append(h("button", { type: "button", class: "kebab", "aria-label": "More actions", "aria-haspopup": "true",
      onclick: (e) => { e.stopPropagation(); openMenu(e.currentTarget, o.menu, "tile"); } }, icon("more")));
    if (click) {
      el.addEventListener("click", o.onclick);
      el.addEventListener("keydown", (e) => { if ((e.key === "Enter" || e.key === " ") && e.target === el) { e.preventDefault(); o.onclick(e); } });
    }
    return el;
  }
  const excerpt = (s, n) => { s = String(s || "").replace(/\s+/g, " ").trim(); return s.length > n ? s.slice(0, n - 1) + "…" : s; };

  // ---- Home: the numbers that matter, and which models pass most
  const plural = (n, one, many) => `${n.toLocaleString()} ${n === 1 ? one : many || one + "s"}`;
  const ago = (d) => {
    if (!d) return "";
    const today = new Date(); today.setHours(0, 0, 0, 0);
    const day = new Date(d); day.setHours(0, 0, 0, 0);
    const diff = Math.round((today - day) / 864e5);
    return diff === 0 ? "today" : diff === 1 ? "yesterday" : diff < 7 ? "on " + day.toLocaleDateString([], { weekday: "long" })
      : "on " + day.toLocaleDateString([], { day: "numeric", month: "short" });
  };
  const setsOf = (r) => (r.profiles && r.profiles.length ? r.profiles : ["default"]);
  let homeLoading = null;
  const homeFailed = new Set(); // runs that would not load (deleted elsewhere, say): not asked for again
  // Home needs every finished run of the bench it shows; fetch the missing ones once, then draw again
  function loadForHome(ids) {
    const need = ids.filter((id) => !state.loaded.has(id) && !homeFailed.has(id)).slice(0, 40);
    if (STATIC || homeLoading || !need.length) return !!homeLoading;
    homeLoading = Promise.all(need.map((id) => api("/api/runs/" + id).then((r) => state.loaded.set(id, r)).catch(() => homeFailed.add(id))))
      .then(() => { homeLoading = null; if (top() === "home") renderHome(); });
    return true;
  }
  function renderHome() {
    renderHomeApps();
    const st = $("#home-status");
    st.innerHTML = "";
    if (STATIC) st.append(h("span", { class: "conn" }, "Offline report"));
    else if (state.ollama) st.append(h("span", { class: "conn" + (state.ollama.ok ? " ok" : "") },
      state.ollama.ok ? `Ollama · ${state.ollama.n} model${state.ollama.n === 1 ? "" : "s"}` : "Ollama isn’t running"));
    const runs = state.runsMeta.filter((r) => r.status !== "running");
    // now: a run in progress, or the way to a first run
    const now = $("#home-now");
    now.innerHTML = "";
    const a = state.active;
    if (a) now.append(tile({ icon: "play", title: `${a.name || "A run"} is running`, sub: "Open it to watch the answers come in", onclick: () => setStack(["home", "running"]) }));
    else if (!runs.length && !STATIC) now.append(tile({ icon: "play", title: "Run the built-in Default bench", sub: "100 tasks, 10 levels: a quick first look at your models",
      onclick: () => runBench("default") }));
    // at a glance: four numbers
    const sum = (k) => runs.reduce((s, r) => s + (r[k] || 0), 0);
    const scored = sum("scored"), passed = sum("passed");
    const models = new Set(runs.flatMap((r) => r.models || []));
    const benches = STATIC ? [...new Set(runs.flatMap(setsOf))] : infoProfiles();
    const tasks = STATIC ? 0 : benches.reduce((s, p) => s + (p.tasks || 0), 0);
    const newest = runs.find((r) => r.created);
    const stat = (lab, value, sub, onclick, title) => h(onclick ? "button" : "div", { type: onclick ? "button" : null, class: "stat", onclick, title },
      h("span", { class: "lab" }, lab), h("span", { class: "num" }, value), h("span", { class: "cnt" }, sub));
    const stats = $("#home-stats");
    stats.innerHTML = "";
    stats.append(
      stat("Benches", benches.length.toLocaleString(), STATIC ? "in this report" : plural(tasks, "task"), STATIC ? null : () => openCard("benches"), "Open your benches"),
      stat("Runs", runs.length.toLocaleString(), newest ? "last " + ago(newest.created) : "none yet", () => openCard("runs"), "Open your runs"),
      stat("Models tested", models.size.toLocaleString(), plural(scored, "answer"), runs.length ? () => openCard("runs") : null, "Open your runs"),
      stat("Pass rate", scored ? pct(passed / scored) : "–", scored ? `${plural(scored - passed, "answer")} failed` : "no answers yet", null,
        "Every checked answer of every run. Errors (timeouts, rate limits) are not answers and are left out."));
    // which models pass most, on one bench
    const box = $("#home-models");
    box.innerHTML = "";
    const withRuns = [...new Set(runs.flatMap(setsOf))];
    if (!withRuns.length || !STATIC) return;
    if (!withRuns.includes(state.homeBench)) state.homeBench = newest ? setsOf(newest)[0] : withRuns[0];
    const bench = state.homeBench;
    const benchRuns = runs.filter((r) => setsOf(r).includes(bench));
    const loading = loadForHome(benchRuns.map((r) => r.id));
    const lenient = state.filters.scoring === "lenient";
    const per = new Map();
    for (const r of benchRuns) {
      const run = state.loaded.get(r.id);
      for (const x of (run && run.results) || []) {
        if (x.skipped || x.error || (x.profile && x.profile !== "default" ? x.profile : "default") !== bench) continue;
        const m = per.get(x.model) || per.set(x.model, { model: x.model, n: 0, p: 0 }).get(x.model);
        m.n++;
        if (lenient && x.lenient_pass != null ? x.lenient_pass : x.pass) m.p++;
      }
    }
    const rows = [...per.values()];
    // a model with a handful of answers shouldn't top the list: rank those with at least a quarter of the most-tested one's answers (10+)
    const maxN = Math.max(0, ...rows.map((m) => m.n)), minN = Math.min(maxN, Math.max(10, Math.ceil(maxN / 4)));
    const ranked = rows.filter((m) => m.n >= minN).sort((x, y) => y.p / y.n - x.p / x.n || y.n - x.n);
    const head = h("div", { class: "tile-head" },
      h("div", null, h("div", { class: "t-title" }, "Best on " + profileLabel(bench)),
        h("div", { class: "t-sub" }, `Pass rate per model with all its settings combined, over ${plural(benchRuns.length, "run")} of this bench. The full ranking scores each setting on its own.`)),
      withRuns.length > 1 ? h("div", { class: "chips" }, withRuns.map((p) => h("button", { type: "button", class: "chip", "aria-pressed": p === bench ? "true" : "false",
        onclick: () => { state.homeBench = p; renderHome(); } }, profileLabel(p)))) : null);
    const list = h("div", { class: "mlist" });
    if (!ranked.length) list.append(h("p", { class: "muted" }, loading ? "Loading the runs…" : "No checked answers on this bench yet."));
    ranked.slice(0, 5).forEach((m, i) => {
      const r = m.p / m.n;
      list.append(h("div", { class: "mrow", title: `${m.model}: ${m.p} of ${m.n} answers passed` },
        h("span", { class: "rk" }, i + 1),
        h("div", { class: "nm" }, h("div", { class: "mono" }, m.model), h("div", { class: "t-small" }, `${m.p.toLocaleString()} passed · ${(m.n - m.p).toLocaleString()} failed`)),
        h("div", { class: "mbar", role: "img", "aria-label": pct(r) + " passed" }, h("i", { style: `width:${(r * 100).toFixed(1)}%` })),
        h("span", { class: "pc" }, pct(r))));
    });
    const left = rows.length - ranked.length;
    const foot = h("div", { class: "cv-actions spread" },
      h("span", { class: "t-small" }, left ? `${plural(left, "model")} with under ${minN} answers left out` : ""),
      h("button", { type: "button", onclick: () => openBenchResult(bench, benchRuns) },
        "See the full ranking →"));
    box.append(h("div", { class: "tile tile-col" }, head, list, ranked.length ? foot : null));
  }
  // every run of one bench, ranked
  async function openBenchResult(bench, runs) {
    state.selectedRuns = new Set(runs.map((r) => r.id));
    state.filters.profile = bench; state.excluded.clear(); state.compare = []; state.slots.clear();
    state.screen = "ranking"; store.set("screen", "ranking");
    selectionChanged();
    await ensureLoaded();
    MODEL = null;
    setStack(["home", "runs", "result"]);
  }

  // ---- Apps (v2): an app is a bench with a description. Home shows each one with its four steps
  // (Describe, Bench, Run, Results) and the next thing to do; every step stays clickable.
  const na = { edit: null, levels: 5, cats: 4, per: 2, check: 0, skip: false };
  let ACROSS = null, acrossLoading = null;
  function loadAcross(force) {
    if (STATIC) return Promise.resolve(null);
    if (ACROSS && !force) return Promise.resolve(ACROSS);
    if (!acrossLoading) acrossLoading = api("/api/across").then((j) => { ACROSS = j; return j; }).finally(() => { acrossLoading = null; });
    return acrossLoading;
  }
  const jsonPost = (body) => ({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const claudeCodeOn = () => !!store.get("claudeCode", false);
  const profileById = (id) => infoProfiles().find((p) => p.id === id);
  async function refreshInfo() {
    try { state.info = await api("/api/info"); applyInfo(); } catch (e) { /* keep the old info */ }
  }
  // the builder list is cloud first: your own Claude Code (when turned on in More), the Claude API, OpenRouter, other clouds, then this machine
  function builderProviders() {
    const list = ((state.info && state.info.providers) || []).filter((p) => !p.opt_in || (claudeCodeOn() && p.available));
    const rank = (p) => (p.name === "claude-code" ? 0 : p.name === "anthropic" ? 1 : p.name === "openrouter" ? 2 : !p.local ? 3 : 4);
    return list.slice().sort((a, b) => rank(a) - rank(b));
  }
  function defaultBuilder() {
    const list = builderProviders();
    const p = list.find((x) => x.name === "claude-code") || list.find((x) => !x.local && x.key_set) || list.find((x) => x.name === "ollama") || list[0];
    return p ? { provider: p.name, model: p.name === "claude-code" ? "sonnet" : "" } : null;
  }

  function appSteps(p) {
    const runs = state.runsMeta.filter((r) => r.status !== "running" && setsOf(r).includes(p.id));
    const described = !!(p.description && p.description.trim());
    const nl = Object.keys(p.levels || {}).length;
    let best = null;
    for (const row of (ACROSS && ACROSS.rows) || []) {
      const c = row.cells[p.id];
      if (!c || c.scored < 10) continue;
      const rate = c.passed / c.scored;
      if (!best || (c.current && !best.current) || (c.current === best.current && rate > best.rate)) best = { row, rate, current: c.current };
    }
    const steps = [
      { id: "describe", title: "Describe", done: described,
        sub: !described ? (p.writable === false ? "built-in" : "add a description") : p.app && p.app.reply_format ? "replies: " + excerpt(p.app.reply_format, 32) : "described" },
      { id: "bench", title: "Bench", done: p.tasks > 0, sub: p.tasks ? `${plural(p.tasks, "task")} · ${plural(nl, "level")}` : "not written yet" },
      { id: "run", title: "Run", done: runs.length > 0, sub: runs.length ? "last " + ago(runs[0].created) : "not run yet" },
      { id: "results", title: "Results", done: !!best, sub: best ? `${best.row.model} · ${pct(best.rate)}` : runs.length ? "open the runs" : "nothing yet" },
    ];
    const next = steps.find((s) => !s.done && !(s.id === "describe" && p.writable === false) && !(s.id === "results" && runs.length));
    return { steps, next, runs };
  }
  function appCard(p) {
    const { steps, next, runs } = appSteps(p);
    const act = {
      describe: () => openApp(p.id),
      bench: () => { if (p.tasks) { setLibProfile(p.id); setStack(["home", "benches", "bench"]); } else openApp(p.id, true); },
      run: () => (toolOf(p.id) ? openTool(p.id) : runBench(p.id)),
      results: () => (runs.length ? openBenchResult(p.id, runs) : runBench(p.id)),
    };
    const label = { describe: "Describe the app", bench: "Make the bench", run: "Run it", results: "See results" };
    const action = next || steps[3];
    const list = h("ol", { class: "app-steps" }, steps.map((s, i) => h("li", null,
      h("button", { type: "button", class: "app-step" + (s.done ? " done" : "") + (next && next.id === s.id ? " next" : ""), onclick: act[s.id],
        "aria-label": `Step ${i + 1}, ${s.title}: ${s.sub}${s.done ? ", done" : ""}` },
      h("span", { class: "n", "aria-hidden": "true" }, h("span", { class: "dot" }), String(i + 1)),
      h("span", { class: "s-title" }, s.title), h("span", { class: "s-sub" }, s.sub)))));
    const menu = [["Describe…", act.describe], p.tasks ? ["Open the bench", () => { setLibProfile(p.id); setStack(["home", "benches", "bench"]); }] : null,
      ["Run this bench", act.run], runs.length ? ["See results", act.results] : null,
      runs.length && toolOf(p.id) ? ["Save or copy results", act.run] : null];
    return h("div", { class: "tile tile-col app-card" },
      h("div", { class: "app-head" },
        h("div", null, h("div", { class: "t-title" }, p.name || p.id),
          h("div", { class: "t-sub" }, p.description ? excerpt(p.description, 120) : p.default ? "The built-in bench: general skills, from easy to hard." : "No description yet.")),
        h("button", { type: "button", class: "kebab", "aria-label": "More actions for " + (p.name || p.id), "aria-haspopup": "true",
          onclick: (e) => openMenu(e.currentTarget, menu, "tile") }, icon("more"))),
      list,
      h("div", { class: "app-foot" },
        h("span", { class: "t-small" }, next ? "Next: " + label[next.id].toLowerCase() : `${plural(runs.length, "run")} so far`),
        h("button", { type: "button", class: next ? "primary" : "", onclick: act[action.id] }, label[action.id])));
  }
  function renderHomeApps() {
    const box = $("#home-apps");
    box.innerHTML = "";
    $("#home-app-actions").hidden = !!STATIC;
    if (STATIC) { $("#home-title").textContent = "Your benches, in focus."; return; }
    const enabled = !!(state.info && state.info.profiles_enabled);
    $("#app-new").disabled = !enabled;
    $("#app-new").title = enabled ? "Describe a new app and make its bench" : "Start the app with -profiles <folder> to add apps.";
    const finished = state.runsMeta.filter((r) => r.status !== "running");
    $("#tool-open").disabled = !enabled;
    $("#across-open").disabled = !finished.length;
    const profs = infoProfiles().slice().sort((a, b) => (a.default ? 1 : 0) - (b.default ? 1 : 0) ||
      (b.description ? 1 : 0) - (a.description ? 1 : 0) || String(a.name || a.id).localeCompare(String(b.name || b.id)));
    for (const p of profs) box.append(appCard(p));
    if (!ACROSS && finished.length) loadAcross().then(() => { if (top() === "home") renderHomeApps(); }).catch(() => { /* the cards work without it */ });
  }

  // ---- Describe: a new app, or an existing one (name, description, details, size, builder), then make its bench
  function openApp(id, toBench) {
    na.edit = id || null;
    fillApp();
    openCard("newapp");
    if (toBench) requestAnimationFrame(() => $("#na-bench").scrollIntoView({ block: "start" }));
  }
  function fillApp() {
    $("#na-form").reset();
    const p = na.edit ? profileById(na.edit) : null;
    const app = (p && p.app) || {}, gen = app.generation || {};
    na.levels = gen.levels || 5; na.cats = gen.categories || 4; na.per = gen.per_cell || 2; na.skip = false;
    na.builder = gen.builder || defaultBuilder();
    $("#na-name").value = p ? p.name || p.id : "";
    $("#na-desc").value = (p && p.description) || "";
    $("#na-sys").value = (p && p.system_prompt) || "";
    $("#na-samples").value = app.samples || "";
    $("#na-format").value = app.reply_format || "";
    $("#na-more").open = !!(app.samples || app.reply_format || (p && p.system_prompt));
    $("#na-check").textContent = $("#na-error").textContent = $("#na-test-status").textContent = "";
    const hasTasks = !!(p && p.tasks);
    $("#na-bench").hidden = hasTasks;
    $("#na-size").hidden = hasTasks;
    $("#na-note").textContent = hasTasks ? `${p.name || p.id} already has a bench of ${plural(p.tasks, "task")}. Open it from the app card to change its tasks.` : "";
    $("#na-crumb").textContent = p ? "APP · " + (p.name || p.id).toUpperCase() : "NEW APP";
    $("#na-title").textContent = p ? `Describe ${p.name || p.id}.` : "Describe the app you’re building.";
    $("#na-save").textContent = p ? "Save" : "Create app";
  }
  function renderNewApp() {
    $("#na-levels").textContent = na.levels; $("#na-cats").textContent = na.cats; $("#na-per").textContent = na.per;
    $("#na-total").textContent = plural(na.levels * na.cats * na.per, "task") + " in all";
    const sel = $("#na-builder-provider"), list = builderProviders();
    sel.innerHTML = "";
    for (const p of list) sel.append(h("option", { value: p.name }, p.label + (p.needs_key && !p.key_set ? " · key not set" : "")));
    const cur = na.builder || defaultBuilder();
    if (cur && list.some((p) => p.name === cur.provider)) { sel.value = cur.provider; $("#na-builder-model").value = cur.model || ""; }
    builderChanged(false);
  }
  function builderChanged(clearModel) {
    const p = builderProviders().find((x) => x.name === $("#na-builder-provider").value) || {};
    if (clearModel) $("#na-builder-model").value = p.name === "claude-code" ? "sonnet" : "";
    const where = p.name === "claude-code" ? "Your description goes to Anthropic through your own Claude Code, using your plan’s limits."
      : p.local ? "Your description stays on this machine." : p.label ? `Your description is sent to ${p.label}.` : "";
    const key = p.needs_key && !p.key_set ? ` Set ${p.key_env} before starting llm-bench.` : "";
    $("#na-gen-note").textContent = where + key;
    $("#na-test-status").textContent = "";
    const dl = $("#na-builder-models");
    dl.innerHTML = "";
    if (!p.name || (p.needs_key && !p.key_set)) return;
    api(`/api/models?provider=${encodeURIComponent(p.name)}`).then((res) => {
      if ($("#na-builder-provider").value !== p.name) return;
      for (const m of (res.models || []).slice(0, 400)) dl.append(h("option", { value: m.id }, m.name && m.name !== m.id ? m.name : ""));
    }).catch(() => { /* type a model id instead */ });
  }
  async function testBuilder() {
    const st = $("#na-test-status"), provider = $("#na-builder-provider").value, model = $("#na-builder-model").value.trim();
    if (!model) { st.textContent = "Type or pick a model first."; $("#na-builder-model").focus(); return; }
    st.textContent = "Testing…";
    $("#na-test").disabled = true;
    try {
      const r = await api("/api/providers/test", jsonPost({ provider, model }));
      st.textContent = r.ok ? `Works: it replied “${excerpt(r.reply, 40)}” in ${secs(r.seconds)}.` : "Didn’t work: " + r.error;
    } catch (e) { st.textContent = "Didn’t work: " + e.message; } finally { $("#na-test").disabled = false; }
  }
  function uniqueAppId(name) {
    const taken = new Set(infoProfiles().map((p) => p.id));
    const base = slug(name) || "app";
    let id = base;
    for (let i = 2; taken.has(id); i++) id = base.slice(0, 36) + "-" + i;
    return id;
  }
  function appFields() {
    const p = na.edit ? profileById(na.edit) : null, old = (p && p.app) || {};
    const model = $("#na-builder-model").value.trim();
    return {
      name: $("#na-name").value.trim(), description: $("#na-desc").value.trim(), system_prompt: $("#na-sys").value.trim(),
      app: { ...old, samples: $("#na-samples").value.trim(), reply_format: $("#na-format").value.trim(),
        generation: { ...(old.generation || {}), builder: model ? { provider: $("#na-builder-provider").value, model } : undefined,
          levels: na.levels, categories: na.cats, per_cell: na.per } },
    };
  }
  async function copyAppPrompt() {
    const f = appFields(), err = $("#na-error");
    err.textContent = "";
    if (!f.name || !f.description) { err.textContent = "Give the app a name and say what it should do first: the prompt is made from them."; return; }
    let text;
    try {
      text = (await api("/api/apps/prompt", jsonPost({ id: na.edit || uniqueAppId(f.name), name: f.name, description: f.description, system_prompt: f.system_prompt,
        samples: f.app.samples, reply_format: f.app.reply_format, levels: na.levels, categories: na.cats, per_cell: na.per }))).prompt;
    } catch (e) { err.textContent = e.message; return; }
    try {
      await navigator.clipboard.writeText(text);
      toast("Prompt copied. Paste it into ChatGPT or claude.ai, then paste the whole reply here.");
    } catch (e) {
      const area = h("textarea", { rows: 18, class: "mono", readonly: true, spellcheck: "false" });
      area.value = text;
      const note = h("span", { class: "muted small" });
      openDialog("Prompt for your app", h("div", { class: "tiles" }, h("p", { class: "muted small" }, "Copy it, paste it into ChatGPT, claude.ai or any assistant, then paste the reply back."), area),
        [note, h("button", { type: "button", class: "primary", onclick: () => { area.select(); document.execCommand("copy"); note.textContent = "Copied ✓"; } }, "Copy")], true);
      area.select();
    }
  }
  // the pasted reply is checked as you paste, without creating anything
  const checkReply = debounce(async () => {
    const text = $("#na-reply").value.trim(), out = $("#na-check"), n = ++na.check;
    na.skip = false;
    if (!text) { out.textContent = ""; return; }
    out.textContent = "Checking…";
    let res, j = {};
    try {
      res = await fetch("/api/profiles", jsonPost({ id: "check-" + Math.random().toString(36).slice(2, 8), dry_run: true, bundle: text }));
      try { j = await res.json(); } catch (x) { /* not JSON */ }
    } catch (e) { if (n === na.check) out.textContent = "Couldn’t check it: " + e.message; return; }
    if (n !== na.check) return;
    out.textContent = replySummary(res.ok, j);
  }, 450);
  function replySummary(ok, j) {
    const rep = j.report;
    if (ok && rep) {
      const levels = (rep.new_levels || []).length, cats = (rep.new_categories || []).length;
      return `✓ ${plural(rep.added.length, "task")}` + (levels ? ` in ${plural(levels, "level")}` : "") + (cats ? ` and ${plural(cats, "category", "categories")}` : "") + ". Ready.";
    }
    const issues = (rep && rep.errors) || [];
    if (!issues.length) return j.error || "That doesn’t look like a bench yet.";
    const bad = new Set(issues.filter((x) => x.index >= 0).map((x) => x.index)).size;
    const whole = issues.some((x) => x.index < 0);
    if (bad && !whole && rep.received > bad) {
      na.skip = true;
      return `${plural(rep.received - bad, "task")} are fine; ${plural(bad, "task")} will be left out (${excerpt(issues[0].message, 90)}).`;
    }
    return `${plural(issues.length, "problem")}: ${excerpt(issues[0].message, 140)}`;
  }
  async function saveApp(e) {
    if (e) e.preventDefault();
    const err = $("#na-error"), f = appFields();
    err.textContent = "";
    if (!f.name) { err.textContent = "Give the app a name."; $("#na-name").focus(); return; }
    if (!f.description) { err.textContent = "Say what the app should do: the bench is written from it."; $("#na-desc").focus(); return; }
    const reply = $("#na-bench").hidden ? "" : $("#na-reply").value.trim();
    $("#na-save").disabled = true;
    try {
      let msg;
      if (!na.edit) {
        const body = { id: uniqueAppId(f.name), ...f, via: reply ? "copy-prompt" : "" };
        if (reply) { body.bundle = reply; body.skip_invalid = na.skip; }
        const res = await fetch("/api/profiles", jsonPost(body));
        let j = {};
        try { j = await res.json(); } catch (x) { /* not JSON */ }
        if (!res.ok) { err.textContent = j.report ? "The reply can’t be used: " + replySummary(false, j) : j.error || "Could not create the app."; return; }
        msg = `Created “${j.profile.name}”` + (j.report ? ` with ${plural(j.report.added.length, "task")}.` : ". Next: make its bench.");
      } else {
        const id = na.edit;
        await api("/api/profiles/" + encodeURIComponent(id), { method: "PUT", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name: f.name, description: f.description, system_prompt: f.system_prompt, app: f.app }) });
        msg = `Saved ${f.name}.`;
        if (reply) {
          const res = await fetch(`/api/library/import?profile=${encodeURIComponent(id)}${na.skip ? "&skip_invalid=1" : ""}`, { method: "POST", body: reply });
          let j = {};
          try { j = await res.json(); } catch (x) { /* not JSON */ }
          if (!res.ok) { err.textContent = "Saved the description, but the reply can’t be used: " + replySummary(false, j); await refreshInfo(); return; }
          const added = j.report ? j.report.added.length : 0;
          const app = { ...f.app, source: [...(f.app.source || []), { via: "copy-prompt", tasks: added, at: new Date().toISOString() }] };
          // the assistant proposes a system prompt when none was given
          let sys = f.system_prompt;
          if (!sys) { const b = parseReply(reply); sys = (b && b.profile && b.profile.system_prompt) || ""; }
          await api("/api/profiles/" + encodeURIComponent(id), { method: "PUT", headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ app, ...(sys ? { system_prompt: sys } : {}) }) });
          msg = `Saved ${f.name} with ${plural(added, "task")}.`;
        }
      }
      await refreshInfo();
      ACROSS = null; MODEL = null;
      toast(msg);
      setStack(["home"]);
    } catch (x) {
      err.textContent = x.message;
    } finally {
      $("#na-save").disabled = false;
    }
  }
  function parseReply(text) {
    try { return JSON.parse(text); } catch (e) {
      const m = String(text).match(/```(?:json)?[ \t]*\r?\n([\s\S]*?)```/);
      if (m) try { return JSON.parse(m[1]); } catch (x) { /* not JSON */ }
    }
    return null;
  }
  function wireApps() {
    $("#app-new").onclick = () => openApp(null);
    $("#across-open").onclick = () => openCard("across");
    wireTool();
    $("#na-form").onsubmit = saveApp;
    for (const b of $$("#na-form [data-na]")) b.onclick = () => {
      const k = b.dataset.na, lim = { levels: [1, 10], cats: [1, 8], per: [1, 5] }[k];
      na[k] = Math.max(lim[0], Math.min(lim[1], na[k] + Number(b.dataset.d)));
      renderNewApp();
    };
    $("#na-builder-provider").onchange = () => builderChanged(true);
    $("#na-builder-model").onchange = () => { $("#na-test-status").textContent = ""; };
    $("#na-test").onclick = testBuilder;
    $("#na-copy").onclick = copyAppPrompt;
    $("#na-reply").oninput = checkReply;
    $("#ax-shared").onchange = (e) => { store.set("axShared", e.target.checked); renderAcross(); };
    $("#ax-best").onchange = (e) => { store.set("axBest", e.target.checked); renderAcross(); };
    $("#ax-speed-app").onchange = () => renderAcrossSpeed();
  }

  // ---- Models across apps: a model × app heatmap, an overall table that is fair about coverage, speed, and a page per model
  const modeLabel = (m) => (m === "on" ? "thinking" : m === "off" ? "no thinking" : "default thinking");
  function axRowLabel(r, best) { return best ? r.model : `${r.model} · ${modeLabel(r.mode)} · ${r.variant === "example" ? "example" : "plain"}`; }
  function axData() {
    const best = $("#ax-best").checked;
    let rows = ACROSS.rows;
    if (best) {
      // each model keeps, per app, its best setting there
      const by = new Map();
      for (const r of rows) {
        const k = r.provider + "|" + r.model;
        const m = by.get(k) || by.set(k, { key: k, provider: r.provider, model: r.model, size_bytes: r.size_bytes, cells: {} }).get(k);
        for (const [app, c] of Object.entries(r.cells)) {
          const o = m.cells[app];
          if (!o || (c.current && !o.current) || (c.current === o.current && c.passed / c.scored > o.passed / o.scored)) m.cells[app] = c;
        }
      }
      rows = [...by.values()];
    }
    const apps = ACROSS.apps.filter((a) => rows.some((r) => r.cells[a.id]));
    const median = (xs) => { const s = xs.slice().sort((a, b) => a - b); return s.length ? (s.length % 2 ? s[(s.length - 1) / 2] : (s[s.length / 2 - 1] + s[s.length / 2]) / 2) : null; };
    for (const a of apps) a._median = median(rows.map((r) => r.cells[a.id]).filter(Boolean).map((c) => c.passed / c.scored));
    apps.sort((a, b) => (b._median ?? 0) - (a._median ?? 0)); // easiest first: harder benches to the right
    const shared = apps.filter((a) => rows.every((r) => r.cells[a.id]));
    let use = apps, note = "";
    if ($("#ax-shared").checked) {
      if (shared.length) use = shared;
      else note = rows.length > 1 ? "No app was run by every model, so the overall table ranks models that ran more apps first, then by average pass rate." : "";
    }
    const out = rows.map((r) => {
      const cells = use.map((a) => [a, r.cells[a.id]]).filter(([, c]) => c);
      const rates = cells.map(([a, c]) => ({ a, rate: c.passed / c.scored }));
      const all = apps.map((a) => r.cells[a.id]).filter(Boolean);
      const sorted = rates.slice().sort((x, y) => y.rate - x.rate);
      return { r, label: axRowLabel(r, best), avg: rates.length ? rates.reduce((s, x) => s + x.rate, 0) / rates.length : null,
        coverage: all.length, best: sorted[0], worst: sorted.length > 1 ? sorted[sorted.length - 1] : null,
        sec: median(all.map((c) => c.avg_seconds).filter((x) => x > 0)), size: r.size_bytes };
    });
    // with no app every model ran, a model that ran one easy app must not outrank one that ran them all: coverage first
    const byCoverage = !!note;
    out.sort((x, y) => (byCoverage ? y.coverage - x.coverage : 0) || (y.avg ?? -1) - (x.avg ?? -1) || y.coverage - x.coverage || x.label.localeCompare(y.label));
    return { rows: out, apps, use, note, byCoverage, shared: $("#ax-shared").checked && shared.length };
  }
  function renderAcross() {
    $("#ax-shared").checked = store.get("axShared", true);
    $("#ax-best").checked = store.get("axBest", true);
    if (!ACROSS) {
      $("#ax-heat").innerHTML = '<p class="muted">Loading your runs…</p>';
      loadAcross().then(() => { if (top() === "across") renderAcross(); }).catch((e) => { $("#ax-heat").textContent = "Could not load: " + e.message; });
      return;
    }
    const d = axData();
    $("#ax-note").textContent = d.note;
    const heat = $("#ax-heat");
    heat.innerHTML = "";
    if (!d.rows.length) { heat.append(h("p", { class: "muted" }, "No finished runs yet. Run a bench, then come back.")); $("#ax-overall").innerHTML = ""; return; }
    const t = h("table", { class: "heat" });
    t.append(h("thead", null, h("tr", null, h("th", null, "Model"), d.apps.map((a) => h("th", { title: a.exists ? "" : "This bench no longer exists" }, a.name)))));
    const tb = h("tbody");
    for (const x of d.rows) {
      const tr = h("tr", null, h("th", null, h("button", { type: "button", onclick: () => openAcrossModel(x, d), title: "Open this model’s page" }, x.label)));
      for (const a of d.apps) {
        const c = x.r.cells[a.id];
        if (!c) { tr.append(h("td", { class: "empty-cell", "aria-label": "not run" }, "–")); continue; }
        const rate = c.passed / c.scored;
        const td = h("td", { class: "click" + (c.current ? "" : " old"), style: seqStyle(rate), tabindex: "0", role: "button",
          "aria-label": `${x.label} on ${a.name}: ${pct(rate)}${c.current ? "" : ", older bench"}. Open the run.` }, Math.round(rate * 100));
        const lo = wilson(c.passed, c.scored) || [0, 1];
        attachTip(td, `<b>${esc(x.label)}</b><br>${esc(a.name)}: ${pct(rate)} <span class="t-sub">(${c.passed}/${c.scored})</span>` +
          (c.scored < 20 ? `<br>Few tasks: likely between ${pct(lo[0])} and ${pct(lo[1])}` : "") +
          `<br>${esc(c.run_name || c.run_id)} · ${new Date(c.created).toLocaleDateString()}` + (c.current ? "" : "<br><b>Older version of this bench</b>"));
        const open = () => openRun(c.run_id);
        td.onclick = open;
        td.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(); } };
        tr.append(td);
      }
      tb.append(tr);
    }
    t.append(tb);
    heat.append(t, seqLegend("0%", "100% pass rate"));
    // overall
    $("#ax-overall-sub").textContent = d.shared ? `Average pass rate over the ${plural(d.use.length, "app")} every model ran, so no model gains by skipping a hard bench.`
      : d.byCoverage ? "Models that ran more apps come first; within the same coverage, by average pass rate over the apps they ran." : "Average pass rate over the apps each model ran; compare it with Coverage.";
    const ot = h("table", { class: "grid" });
    ot.append(h("thead", null, h("tr", null, ["#", "Model", "Average pass rate", "Coverage", "Best app", "Weakest app", "Median time", "Size"].map((c) => h("th", null, c)))));
    const ob = h("tbody");
    d.rows.forEach((x, i) => ob.append(h("tr", null,
      h("td", { class: "num" }, x.avg == null ? "" : i + 1),
      h("td", null, h("button", { type: "button", class: "linkish", onclick: () => openAcrossModel(x, d) }, x.label)),
      h("td", { class: "num" }, x.avg == null ? "–" : pct(x.avg)),
      h("td", null, `ran ${x.coverage} of ${d.apps.length}`),
      h("td", null, x.best ? `${x.best.a.name} · ${pct(x.best.rate)}` : "–"),
      h("td", null, x.worst ? `${x.worst.a.name} · ${pct(x.worst.rate)}` : "–"),
      h("td", { class: "num" }, secs(x.sec)),
      h("td", { class: "num" }, x.size ? gb(x.size) : "–"))));
    ot.append(ob);
    $("#ax-overall").innerHTML = "";
    $("#ax-overall").append(ot);
    const sel = $("#ax-speed-app"), keep = sel.value;
    sel.innerHTML = "";
    sel.append(h("option", { value: "" }, "All apps"), d.apps.map((a) => h("option", { value: a.id }, a.name)));
    if (d.apps.some((a) => a.id === keep)) sel.value = keep;
    renderAcrossSpeed(d);
  }
  function renderAcrossSpeed(d) {
    d = d || axData();
    const app = $("#ax-speed-app").value;
    const pts = [];
    for (const x of d.rows) {
      const cells = (app ? [x.r.cells[app]] : d.apps.map((a) => x.r.cells[a.id])).filter((c) => c && c.avg_seconds > 0);
      if (!cells.length) continue;
      const n = cells.reduce((s, c) => s + c.scored, 0);
      pts.push({ x: cells.reduce((s, c) => s + c.avg_seconds * c.scored, 0) / n, y: Math.round(cells.reduce((s, c) => s + c.passed, 0) / n * 100), _l: x.label });
    }
    chartDefaults();
    draw("chart-across", {
      type: "scatter",
      data: { datasets: [{ label: "Models", data: pts, backgroundColor: css("--accent") || "#3b6fd8", borderColor: css("--surface"), borderWidth: 2, pointRadius: 6, pointHoverRadius: 8 }] },
      options: {
        maintainAspectRatio: false,
        scales: {
          x: { type: "logarithmic", title: { display: true, text: "Average time per answer (s, log scale)" }, grid: { color: css("--grid") },
            ticks: { callback: (v) => ([0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50, 100, 200, 500].includes(Number(v)) ? v + "s" : "") } },
          y: { min: 0, max: 100, title: { display: true, text: "Pass rate" }, ticks: { callback: (v) => v + "%" }, grid: { color: css("--grid") } },
        },
        plugins: { legend: { display: false }, tooltip: { callbacks: { title: () => "", label: (ctx) => `${ctx.raw._l}: ${ctx.raw.y}% in ${secs(ctx.raw.x)}` } } },
      },
    });
  }
  function openAcrossModel(x, d) {
    const bar = (label, p, n, sub) => h("div", { class: "mrow", title: `${label}: ${p} of ${n} passed` },
      h("span", { class: "rk" }, ""), h("div", { class: "nm" }, h("div", null, label), sub ? h("div", { class: "t-small" }, sub) : null),
      h("div", { class: "mbar", role: "img", "aria-label": pct(p / n) + " passed" }, h("i", { style: `width:${((p / n) * 100).toFixed(1)}%` })),
      h("span", { class: "pc" }, pct(p / n)));
    const apps = d.apps.filter((a) => x.r.cells[a.id]);
    const levels = new Map(), cats = [];
    for (const a of apps) {
      const c = x.r.cells[a.id];
      for (const [l, v] of Object.entries(c.levels || {})) { const o = levels.get(+l) || levels.set(+l, { p: 0, n: 0 }).get(+l); o.p += v.passed; o.n += v.scored; }
      for (const [k, v] of Object.entries(c.categories || {})) if (v.scored >= 3) cats.push({ label: `${a.name} · ${CAT_LABEL[k] || k}`, p: v.passed, n: v.scored });
    }
    cats.sort((a, b) => b.p / b.n - a.p / a.n);
    const body = h("div", { class: "tiles" },
      h("div", { class: "tile tile-col" }, h("div", { class: "t-title" }, "By app"),
        h("div", { class: "ax-model-bars" }, apps.map((a) => { const c = x.r.cells[a.id]; return bar(a.name, c.passed, c.scored, c.current ? `${secs(c.avg_seconds)} per answer` : "older version of the bench"); }))),
      h("div", { class: "tile tile-col" }, h("div", { class: "t-title" }, "By level, all apps together"),
        h("div", { class: "t-sub" }, "Where it starts to fail. Levels mean different things in different apps, so read this as a rough curve."),
        h("div", { class: "ax-model-bars" }, [...levels.entries()].sort((a, b) => a[0] - b[0]).map(([l, v]) => bar("Level " + l, v.p, v.n)))),
      cats.length > 1 ? h("div", { class: "tile tile-col" }, h("div", { class: "t-title" }, "Strongest and weakest categories"),
        h("div", { class: "ax-model-bars" }, [...cats.slice(0, 3), ...cats.slice(-3).filter((c) => !cats.slice(0, 3).includes(c))].map((c) => bar(c.label, c.p, c.n)))) : null);
    openDialog(x.label, body, [h("button", { type: "button", class: "primary", onclick: (e) => e.target.closest("dialog").close() }, "Close")], true);
  }

  // ---- Benches: create or import one, and the list
  function renderBenches() {
    const profs = infoProfiles();
    $("#benches-crumb").textContent = `Benches · ${profs.length}`;
    const enabled = !!(state.info && state.info.profiles_enabled);
    $("#bench-new").disabled = $("#bench-import").disabled = !enabled;
    $("#benches-note").textContent = enabled ? "" : "Start the app with -profiles <folder> to create or import benches.";
    const box = $("#benches-list");
    box.innerHTML = "";
    for (const p of profs) {
      const nl = new Set([...Object.keys(p.levels || {}).map(Number), ...(p.level_info || []).map((x) => x.level)]).size;
      const nc = (p.categories || []).length;
      const open = () => { setLibProfile(p.id); openCard("bench"); };
      box.append(tile({ icon: "list", title: p.name || p.id,
        sub: `${p.tasks} task${p.tasks === 1 ? "" : "s"} · ${nl} level${nl === 1 ? "" : "s"} · ${nc} categor${nc === 1 ? "y" : "ies"}` + (p.default ? " · built-in" : ""),
        onclick: open,
        menu: [["Open", open], ["Run this bench", () => runBench(p.id)], ["Add tasks", () => addTasksTo(p.id)],
          ["Export JSON", () => { location.href = "/api/library/export?profile=" + encodeURIComponent(p.id); }],
          ["Rename and describe…", () => openEditProfile(p)],
          p.default ? null : "-", p.default ? null : ["Delete bench…", () => deleteProfile(p), "danger"]] }));
    }
  }
  // ---- Test a tool: a tool (such as Redact) hands over its own test questions as one text. Paste it,
  // tick models, press Start. The run uses the tool's settings, and the tool reads the ranking afterwards.
  const tl = { id: "", text: "", found: null, models: null, off: new Set(), check: 0 };
  const toolOf = (id) => { const p = profileById(id); return p && p.app && p.app.tool ? p : null; };
  function resetTool(id) {
    const p = id && toolOf(id);
    Object.assign(tl, { id: p ? id : "", text: "", models: null, found: p ? { id, name: p.name, description: p.description, tasks: p.tasks, app: p.app.tool.app, state: "saved" } : null });
    $("#tl-text").value = $("#tl-error").textContent = "";
  }
  function openTool(id) { resetTool(id); openCard("tool"); }
  async function readTool(text) {
    const n = ++tl.check;
    $("#tl-error").textContent = "";
    if (!text.trim()) { tl.found = null; renderTool(); return; }
    try {
      const f = await api("/api/tools/bench", jsonPost({ text, dry_run: true }));
      if (n !== tl.check) return;
      tl.text = text; tl.found = f;
    } catch (e) {
      if (n !== tl.check) return;
      tl.found = null; $("#tl-error").textContent = e.message[0].toUpperCase() + e.message.slice(1) + ".";
    }
    renderTool();
  }
  async function renderTool() {
    const f = tl.found;
    $("#tl-paste").hidden = !!f;
    $("#tl-found").hidden = $("#tl-models-tile").hidden = $("#tl-actions").hidden = !f;
    $("#tl-title").textContent = f ? `Which model is best for ${f.name}?` : "Paste what the tool copied.";
    if (!f) return;
    $("#tl-name").textContent = f.name;
    $("#tl-desc").textContent = f.description;
    $("#tl-state").textContent = { new: `${plural(f.tasks, "question")}, all made up. Nothing you wrote in ${f.name} is in here.`,
      same: `${plural(f.tasks, "question")}. You already have this bench.`, changed: `${plural(f.tasks, "question")}. ${f.name}’s questions changed, so its older results no longer count.`,
      saved: plural(f.tasks, "question") + "." }[f.state] + (f.kept ? ` The ${plural(f.kept, "task")} you added stay.` : "");
    if (!tl.models) {
      $("#tl-models").replaceChildren(h("p", { class: "muted" }, "Looking for models…"));
      $("#tl-start").disabled = true;
      let list = [], ranked = [];
      try {
        list = (await api("/api/models?provider=ollama")).models || [];
        ranked = (await api(`/api/tools/${encodeURIComponent(f.id)}/ranking`)).models;
      } catch (e) { $("#tl-error").textContent = "Ollama isn’t running. Start Ollama, then open this page again."; }
      if (tl.found !== f) return;
      const had = new Map(ranked.map((r) => [r.model, r]));
      // embedding models can't answer questions
      tl.models = list.filter((m) => !m.cloud && !/embed|bge-|minilm/i.test(m.id)).sort((a, b) => (a.size || 0) - (b.size || 0)).map((m) => ({ id: m.id, size: m.size, was: f.state === "changed" ? null : had.get(m.id) }));
      // tested models start unticked while there are untested ones
      const fresh = tl.models.some((m) => !m.was);
      tl.off = new Set(fresh ? tl.models.filter((m) => m.was).map((m) => m.id) : []);
    }
    $("#tl-models").replaceChildren(...tl.models.map((m) => h("label", { class: "pick-card" },
      h("input", { type: "checkbox", checked: !tl.off.has(m.id), onchange: (e) => { if (e.target.checked) tl.off.delete(m.id); else tl.off.add(m.id); countTool(); } }),
      h("span", { class: "pc-name" }, m.id),
      h("span", { class: "pc-meta" }, [m.size ? (m.size / 1e9).toFixed(1) + " GB" : "", m.was ? `${pct(m.was.passed / m.was.scored)}, tested ${ago(m.was.tested)}` : "not tested yet"].filter(Boolean).join(" · ")))));
    if (!tl.models.length && !$("#tl-error").textContent) $("#tl-error").textContent = "Ollama has no local model yet. Get one with: ollama pull granite4.2:3b";
    $("#tl-save").replaceChildren(...(tl.models.some((m) => m.was) ? [saveResults(f.id, "Save results"), copyResults(f.id, "Copy results")] : []));
    countTool();
  }
  const toolModels = () => (tl.models || []).filter((m) => !tl.off.has(m.id)).map((m) => m.id);
  function countTool() {
    const n = toolModels().length;
    $("#tl-count").textContent = n ? `${plural(n, "model")} × ${plural(tl.found.tasks + (tl.found.kept || 0), "question")}, with the settings ${tl.found.name} uses.` : "Tick at least one model.";
    $("#tl-start").disabled = !n || !!state.active;
    if (state.active) $("#tl-count").textContent = "Another run is still going. Wait until it is done, or stop it.";
  }
  // saves the pasted bench, once
  async function saveTool() {
    if (tl.text) {
      const f = await api("/api/tools/bench", jsonPost({ text: tl.text }));
      tl.text = ""; tl.id = f.id;
      await refreshInfo();
      ACROSS = null;
    } else tl.id = tl.found.id;
    return toolOf(tl.id);
  }
  async function startTool(e) {
    e.preventDefault();
    const models = toolModels();
    $("#tl-error").textContent = "";
    $("#tl-start").disabled = true;
    try {
      const p = await saveTool(), t = p.app.tool;
      const settings = { profiles: [p.id], models, levels: Object.keys(p.levels).map(Number), modes: ["off"], variants: ["plain"], runs: 1, temperature: 0,
        seed: 42, max_tokens: t.max_tokens || 2048, timeout_seconds: 300 };
      state.lastFinished = null;
      state.active = { id: "", name: p.name, done: 0, total: 0 };
      resetLanes();
      setStack(["home", "running"]);
      const meta = await api("/api/runs", jsonPost({ provider: "ollama", name: p.name, settings }));
      const seen = state.active && state.active.id === meta.id;
      state.active = Object.assign({}, meta, seen ? { done: state.active.done } : {});
      if (!seen) { state.feed = []; resetLanes(); }
      renderProgress();
      await refreshMeta();
    } catch (ex) {
      if (state.active && !state.active.id) state.active = null;
      setStack(["home", "tool"]);
      $("#tl-error").textContent = ex.message;
    } finally { renderDock(); }
  }
  // The ranking as JSON, for the tool on another computer.
  async function toolResults(id) {
    const r = await api(`/api/tools/${encodeURIComponent(id)}/ranking`);
    if (!r.models.length) throw new Error("There is nothing to save yet. Run the test with a model on this computer first.");
    return JSON.stringify(r, null, 1);
  }
  const resultsButton = (cls, text, onclick) => h("button", { type: "button", class: cls, onclick }, text);
  const saveResults = (id, text, cls = "linky") => resultsButton(cls, text, async () => {
    try {
      const url = URL.createObjectURL(new Blob([await toolResults(id)], { type: "application/json" }));
      h("a", { href: url, download: `${id}-results.json` }).click();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
      toast("Results saved to your downloads. Drop the file on the tool’s page.");
    } catch (e) { toast(e.message); }
  });
  const copyResults = (id, text, cls = "linky") => resultsButton(cls, text, async () => {
    const got = toolResults(id);
    try {
      // Safari only allows this when the copy starts with the click, before the answer is there
      if (window.ClipboardItem) await navigator.clipboard.write([new ClipboardItem({ "text/plain": got.then((t) => new Blob([t], { type: "text/plain" })) })]);
      else await navigator.clipboard.writeText(await got);
      toast("Results copied. Paste them in the tool, under Import results.");
    } catch (e) {
      let why = "The browser didn’t allow copying. Save the results as a file.";
      try { await got; } catch (x) { why = x.message; }
      toast(why);
    }
  });
  function wireTool() {
    $("#tool-open").onclick = () => openTool();
    $("#tl-text").addEventListener("input", (e) => readTool(e.target.value));
    $("#tl-paste-btn").onclick = async () => {
      let text;
      try { text = await navigator.clipboard.readText(); } catch (e) { $("#tl-error").textContent = "The browser didn’t allow reading the clipboard. Click into the box and paste there."; $("#tl-text").focus(); return; }
      if (!text.trim()) { $("#tl-error").textContent = "The clipboard is empty. Press Test models in the tool first."; return; }
      readTool(text);
    };
    $("#tl-form").addEventListener("submit", startTool);
    $("#tl-more").onclick = async () => { try { const p = await saveTool(); runBench(p.id); } catch (e) { $("#tl-error").textContent = e.message; } };
  }

  function runBench(id) {
    runForm.profiles = new Set([id]); store.set("runProfiles", [...runForm.profiles]);
    runForm.allLevels = true; syncRunLevels();
    openCard("run");
  }
  async function addTasksTo(id) {
    setLibProfile(id);
    try { await loadLibrary(); renderLibrary(); openAddTasks(1); } catch (e) { alert(e.message); }
  }
  function renderBenchCard() {
    if (lib.data) renderLibrary();
    else { $("#lib-title").textContent = profileLabel(lib.profile); $("#lib-summary").textContent = "Bench · loading…"; }
    loadLibrary().then(renderLibrary).catch((e) => { $("#lib-summary").textContent = "Could not load the bench: " + e.message; });
  }

  // ---- New bench: a name, a number of levels, named categories. One atomic create call.
  const nb = { levels: 5, cats: 3, names: [], idTouched: false };
  const slug = (s, sep) => String(s || "").toLowerCase().normalize("NFKD").replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, sep || "-").replace(/^[-_]+|[-_]+$/g, "").slice(0, sep === "_" ? 32 : 40);
  const startMode = () => ($("#nb-start input:checked") || {}).value || "shape";
  function renderNewBench() {
    const enabled = !!(state.info && state.info.profiles_enabled);
    $("#nb-create").disabled = !enabled;
    if (!enabled) $("#nb-error").textContent = "Benches can't be created: start the app with -profiles <folder>.";
    $("#nb-levels").textContent = nb.levels;
    $("#nb-cats").textContent = nb.cats;
    const box = $("#nb-catnames");
    while (box.children.length < nb.cats) {
      const i = box.children.length;
      box.append(h("input", { type: "text", "aria-label": `Category ${i + 1} name`, placeholder: `Category ${i + 1}`, value: nb.names[i] || "",
        oninput: (e) => { nb.names[i] = e.target.value; } }));
    }
    while (box.children.length > nb.cats) box.lastChild.remove();
    const from = $("#nb-from"), keep = from.value;
    from.innerHTML = "";
    for (const p of infoProfiles()) from.append(h("option", { value: p.id }, p.name || p.id));
    if (keep) from.value = keep;
  }
  function wireNewBench() {
    for (const b of $$("#nb-form [data-count]")) b.onclick = () => {
      const k = b.dataset.count;
      nb[k] = Math.max(1, Math.min(k === "levels" ? 20 : 30, nb[k] + Number(b.dataset.d)));
      renderNewBench();
    };
    $("#nb-name").oninput = () => { if (!nb.idTouched) $("#nb-id").value = slug($("#nb-name").value); };
    $("#nb-id").oninput = () => { nb.idTouched = !!$("#nb-id").value; };
    $("#nb-start").onchange = syncStartMode;
    $("#nb-from").onchange = () => { $('#nb-start input[value="copy"]').checked = true; syncStartMode(); };
    $("#nb-form").onsubmit = createBench;
    $("#bench-new").onclick = () => { if (nb.imported) resetNewBench(); openCard("newbench"); };
    $("#bench-import").onclick = () => $("#bench-file").click();
    $("#bench-template").onclick = copyBenchTemplate;
    $("#bench-file").onchange = (e) => { const f = e.target.files[0]; e.target.value = ""; if (f) importBenchFile(f); };
  }
  // a copy or an import brings its own levels and categories: the counters don't apply
  function syncStartMode() {
    const mode = startMode();
    $("#nb-bundle").hidden = mode !== "import";
    $("#nb-shape").hidden = mode === "copy" || mode === "import";
  }
  function resetNewBench() {
    $("#nb-form").reset();
    Object.assign(nb, { levels: 5, cats: 3, names: [], idTouched: false, imported: null });
    $("#nb-catnames").innerHTML = "";
    $("#nb-note").textContent = $("#nb-error").textContent = "";
    $("#nb-more").open = false;
    syncStartMode();
    renderNewBench();
  }
  // Copy prompt template: a prompt an AI assistant follows to write a whole bench that Import bench reads
  async function copyBenchTemplate() {
    let text;
    try { text = (await api("/api/bench-prompt")).prompt; } catch (e) { toast("Could not get the template: " + e.message); return; }
    try {
      await navigator.clipboard.writeText(text);
      toast("Prompt template copied. Fill in the brackets, send it to an AI assistant, then Import bench with its reply.");
    } catch (e) {
      const area = h("textarea", { rows: 18, class: "mono", readonly: true, spellcheck: "false" });
      area.value = text;
      const state = h("span", { class: "muted small" });
      openDialog("Prompt template", h("div", { class: "tiles" },
        h("p", { class: "muted small" }, "Fill in the brackets, send it to an AI assistant, save its reply, then use Import bench."), area),
        [state, h("button", { type: "button", class: "primary", onclick: () => { area.select(); document.execCommand("copy"); state.textContent = "Copied ✓"; } }, "Copy")], true);
      area.select();
    }
  }
  // Import bench: read the file, fill the New bench card with its name and tasks, and let the user check it
  async function importBenchFile(f) {
    let text;
    try { text = await f.text(); } catch (e) { toast("Could not read " + f.name + "."); return; }
    let j = null;
    try { j = JSON.parse(text); } catch (e) {
      // an AI reply: the bench is its first ```json block (the server finds it the same way)
      const m = text.match(/```(?:json)?[ \t]*\r?\n([\s\S]*?)```/);
      if (m) try { j = JSON.parse(m[1]); } catch (x) { /* not JSON either: the server reports it */ }
    }
    const ref = (j && j.profile) || {};
    const tasks = j && Array.isArray(j.tasks) ? j.tasks : null;
    resetNewBench();
    const profs = infoProfiles();
    const taken = new Set(profs.map((p) => p.id)), names = new Set(profs.map((p) => String(p.name || p.id).toLowerCase()));
    let name = String(ref.name || f.name.replace(/\.[^.]+$/, "").replace(/[-_]+/g, " ")).trim() || "Imported bench";
    if (names.has(name.toLowerCase())) name += " (imported)";
    const base = /^[a-z0-9][a-z0-9_-]{0,39}$/.test(ref.id || "") ? ref.id : slug(name) || "imported";
    let id = base;
    for (let i = 2; taken.has(id); i++) id = base.slice(0, 36) + "-" + i;
    $("#nb-name").value = name; $("#nb-id").value = id; nb.idTouched = true;
    $("#nb-desc").value = ref.description || "";
    $("#nb-sys").value = ref.system_prompt || "";
    $('#nb-start input[value="import"]').checked = true;
    $("#nb-bundle").value = text;
    nb.imported = f.name;
    syncStartMode();
    $("#nb-more").open = true;
    if (tasks) {
      const nl = (Array.isArray(j.levels) && j.levels.length) || new Set(tasks.map((t) => t.level)).size;
      const nc = (Array.isArray(j.categories) && j.categories.length) || new Set(tasks.map((t) => t.category)).size;
      $("#nb-note").textContent = `Importing ${f.name}: ${plural(tasks.length, "task")} in ${plural(nl, "level")} and ${plural(nc, "category", "categories")}. Check the name, then Create.`;
    } else $("#nb-note").textContent = `Importing ${f.name}. Its tasks are checked when you create the bench.`;
    openCard("newbench");
  }
  async function createBench(e, skipInvalid) {
    if (e) e.preventDefault();
    const err = $("#nb-error");
    err.textContent = "";
    const name = $("#nb-name").value.trim();
    const id = $("#nb-id").value.trim() || slug(name);
    if (!name) { err.textContent = "Give the bench a name."; $("#nb-name").focus(); return; }
    if (!/^[a-z0-9][a-z0-9_-]{0,39}$/.test(id)) { err.textContent = "The id must be 1–40 lowercase letters, digits, - or _ (open More)."; return; }
    const mode = startMode();
    const body = { id, name, description: $("#nb-desc").value.trim(), system_prompt: $("#nb-sys").value.trim() };
    const levels = Array.from({ length: nb.levels }, (_, i) => ({ level: i + 1 }));
    if (mode === "shape") {
      const used = new Set();
      const categories = Array.from({ length: nb.cats }, (_, i) => {
        const label = (nb.names[i] || "").trim() || `Category ${i + 1}`;
        let cid = slug(label, "_");
        if (!/^[a-z]/.test(cid)) cid = ("c_" + cid).slice(0, 32).replace(/_+$/, "") || `category_${i + 1}`;
        while (used.has(cid)) cid = (cid + "_" + (i + 1)).slice(-32).replace(/^[^a-z]+/, "c");
        used.add(cid);
        return { id: cid, label };
      });
      body.bundle = { categories, levels, tasks: [] };
    } else if (mode === "standard") {
      body.standard_categories = true;
      body.bundle = { categories: [], levels, tasks: [] };
    } else if (mode === "copy") body.from = $("#nb-from").value;
    else {
      if (!$("#nb-bundle").value.trim()) { err.textContent = "Paste or choose a task file."; return; }
      body.bundle = $("#nb-bundle").value;
    }
    if (skipInvalid) body.skip_invalid = true;
    $("#nb-create").disabled = true;
    try {
      const res = await fetch("/api/profiles", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
      let j = {};
      try { j = await res.json(); } catch (x) { /* not JSON */ }
      if (!res.ok) {
        const issues = (j.report && j.report.errors) || [];
        err.textContent = issues.length ? `The file has ${plural(issues.length, "problem")}:` : j.error || "Could not create the bench.";
        if (issues.length) err.append(h("ul", { class: "issue-list" }, j.report.errors.slice(0, 50).map((x) => h("li", null, (x.index >= 0 ? `#${x.index + 1} ` : "") + x.message))));
        // tasks that fail their own check (common in AI-written files) can be left out instead
        const bad = j.report && j.report.errors ? new Set(j.report.errors.filter((x) => x.index >= 0).map((x) => x.index)).size : 0;
        const meta = j.report && j.report.errors ? j.report.errors.some((x) => x.index < 0) : false;
        if (bad && !meta && j.report.received > bad) err.append(h("div", { class: "actions" },
          h("button", { type: "button", onclick: () => createBench(null, true) }, `Create without the ${plural(bad, "rejected task")}`)));
        return;
      }
      lib.flash = `Created the bench “${j.profile.name}”.` + (j.report ? ` Imported ${plural(j.report.added.length, "task")}` +
        (j.report.skipped ? `; left out ${plural(j.report.skipped, "task")} that failed ${j.report.skipped === 1 ? "its" : "their"} own check.` : ".") : "");
      resetNewBench();
      setLibProfile(j.profile.id);
      await libraryChanged();
      state.level = libLevels()[0] || 1;
      setStack(mode === "copy" || mode === "import" ? ["home", "benches", "bench"] : ["home", "benches", "bench", "level"]);
    } catch (x) {
      err.textContent = x.message;
    } finally {
      $("#nb-create").disabled = !(state.info && state.info.profiles_enabled);
    }
  }

  // ---- Level n: fill one level, category by category
  const lvOpen = new Set(); // categories expanded on the Level card
  function renderLevel() {
    if (!lib.data) { loadLibrary().then(() => { renderLibrary(); renderLevel(); }).catch((e) => toast(e.message)); return; }
    const d = lib.data, ro = !d.writable, levels = libLevels();
    if (!levels.includes(state.level)) state.level = levels[0] || 1;
    const n = state.level, i = levels.indexOf(n), info = levelInfo(n);
    const contiguous = levels.every((l, k) => l === k + 1);
    $("#level-crumb").textContent = `${profileLabel(lib.profile)} · level ${n}` + (contiguous ? ` of ${levels.length}` : "");
    $("#level-title").textContent = info.name ? `Level ${n}: ${info.name}.` : `Level ${n}.`;
    for (const b of $$('.cv[data-card="level"] .cv-back-label')) b.textContent = cardLabel(STACK[STACK.length - 2] || "home");
    const strip = $("#level-strip");
    strip.innerHTML = "";
    for (const l of levels) {
      const k = d.tasks.filter((t) => t.level === l).length;
      strip.append(h("button", { type: "button", class: "day" + (l === n ? " on" : ""), "aria-pressed": l === n ? "true" : "false", title: levelInfo(l).name || "Level " + l,
        onclick: () => { state.level = l; renderLevel(); try { history.replaceState(null, "", "#" + routeOf("level")); } catch (e) { /* file URL */ } } },
        h("span", { class: "lab" }, "L" + l), h("span", { class: "num" }, k), h("span", { class: "cnt" }, k === 1 ? "task" : "tasks")));
    }
    const tiles = $("#level-tiles");
    tiles.innerHTML = "";
    if (!d.categories.length) tiles.append(tile({ icon: "layers", title: "No categories yet", sub: "Add some under Levels and categories first", onclick: () => openCard("meta") }));
    for (const c of d.categories) {
      const tasks = d.tasks.filter((t) => t.level === n && t.category === c.id);
      const open = lvOpen.has(c.id);
      tiles.append(tile({ icon: "layers", title: CAT_LABEL[c.id] || c.label || c.id,
        sub: tasks.length ? `${tasks.length} task${tasks.length === 1 ? "" : "s"}` + (open ? "" : " · " + excerpt(tasks[0].prompt, 60)) : "No tasks yet",
        end: tasks.length ? h("span", { class: "t-small" }, open ? "Hide" : "Show") : null,
        onclick: tasks.length ? () => { open ? lvOpen.delete(c.id) : lvOpen.add(c.id); renderLevel(); } : (ro ? null : () => openTaskEditor(null, false, { level: n, category: c.id })),
        menu: ro ? null : [["Add a task here", () => openTaskEditor(null, false, { level: n, category: c.id })]] }));
      if (open) tiles.append(h("div", { class: "tile-sublist" },
        tasks.map((t) => h("button", { type: "button", class: "sub-row", title: "Edit " + t.id, onclick: () => openTaskEditor(t) },
          h("span", { class: "mono" }, t.id), h("span", { class: "txt" }, excerpt(t.prompt, 90)))),
        ro ? null : h("button", { type: "button", class: "sub-row", onclick: () => openTaskEditor(null, false, { level: n, category: c.id }) }, h("span", { class: "txt" }, "＋ Add a task to " + (CAT_LABEL[c.id] || c.id)))));
    }
    for (const id of ["#lv-add", "#lv-import", "#lv-draft"]) $(id).disabled = ro;
    const next = levels[i + 1];
    $("#lv-next").disabled = next == null;
    $("#lv-next").textContent = next == null ? "Last level" : `Level ${next} →`;
  }

  // ---- Run setup
  function renderRunCard() {
    renderRunProfiles(); renderLevelChips(); updateEstimate();
    if (!runForm.started) {
      runForm.started = true;
      // every visit starts on This Mac; each kind remembers its last provider
      if (((state.info && state.info.providers) || []).some((p) => providerKind(p) === "local")) selectKind("local");
      else selectProvider("ollama");
    } else loadRunHistory(); // runs may have finished since the last visit
  }

  // ---- Custom view: tick runs, choose the bench
  function renderCustom() {
    const runs = state.runsMeta.filter((r) => r.status !== "running");
    const setsOf = (r) => (r.profiles && r.profiles.length ? r.profiles : ["default"]);
    const profs = [...new Set(runs.flatMap(setsOf))];
    if (!state.customSet || (state.customSet !== "__all" && !profs.includes(state.customSet)))
      state.customSet = profs.includes(state.filters.profile) ? state.filters.profile : profs[0] || "default";
    const sets = $("#custom-sets");
    sets.innerHTML = "";
    sets.append(h("span", { class: "strip-label" }, "Bench"));
    const chip = (value, label) => h("button", { type: "button", class: "chip", "aria-pressed": state.customSet === value ? "true" : "false",
      onclick: () => { state.customSet = value; renderCustom(); } }, label);
    for (const p of profs) sets.append(chip(p, profileLabel(p)));
    if (profs.length > 1) sets.append(chip("__all", "All, side by side"));
    const shown = state.customSet === "__all" ? runs : runs.filter((r) => setsOf(r).includes(state.customSet));
    const list = $("#custom-runs");
    list.innerHTML = "";
    if (!shown.length) list.append(h("p", { class: "muted" }, "No runs for this bench yet."));
    for (const r of shown) {
      const on = state.selectedRuns.has(r.id);
      list.append(tile({ check: on, title: r.name || r.id,
        sub: [(r.models || []).length + " model" + ((r.models || []).length === 1 ? "" : "s"), levelSpan(r.levels || []), dayOf(r.created)].join(" · "),
        end: [r.scored ? pct(r.passed / r.scored) : "–", `${r.done}/${r.total || r.done}`],
        onclick: () => { on ? state.selectedRuns.delete(r.id) : state.selectedRuns.add(r.id); selectionChanged(); renderCustom(); } }));
    }
    const k = shown.filter((r) => state.selectedRuns.has(r.id)).length;
    $("#custom-count").textContent = `${k} of ${shown.length} ticked`;
    $("#custom-next").disabled = !k;
    $("#custom-next").onclick = async () => {
      const ids = new Set(shown.map((r) => r.id));
      state.selectedRuns = new Set([...state.selectedRuns].filter((id) => ids.has(id)));
      state.filters.profile = state.customSet; state.compare = []; state.slots.clear(); state.excluded.clear();
      selectionChanged();
      await ensureLoaded();
      MODEL = null;
      openCard("models");
    };
  }

  // ---- Choose models: include or leave out each configuration; star up to 6 to compare
  function renderModelsCard() {
    MODEL = MODEL || buildModel();
    const box = $("#models-list");
    box.innerHTML = "";
    if (!MODEL.results.length) { box.append(h("p", { class: "muted" }, "No runs ticked. Go back and tick some.")); $("#models-next").disabled = true; return; }
    computeDashboard(); // also fills the default comparison
    const all = configsOf(filtered(MODEL, true));
    for (const c of all) {
      const inc = !state.excluded.has(c.key), on = state.compare.includes(c.key);
      box.append(tile({ check: inc, ring: { rate: c.stats.acc, color: on && inc ? colorOf(c.key) : null }, title: c.model,
        sub: `${cfgWords(c)} · ${c.stats.attempted} answers`, end: [pct(c.stats.acc), secs(c.stats.avgSec)],
        onclick: () => { inc ? state.excluded.add(c.key) : state.excluded.delete(c.key); MATRIX = null; renderModelsCard(); },
        star: { on: on && inc, onclick: () => { state.excluded.delete(c.key); toggleCompare(c.key); } } }));
    }
    const n = all.filter((c) => !state.excluded.has(c.key)).length;
    $("#models-count").textContent = `${n} of ${all.length} included · ${state.compare.length} compared`;
    $("#models-next").disabled = !n;
  }

  // ---- colour schemes: the app's own (sage and terracotta) plus the 15 MoniForge schemes. Layout never changes;
  // only the frame colours do. Data colours stay fixed so charts read the same in every scheme.
  const SCHEMES = [["","Strength Radar","#886653","#36463b","#c08a6c","#dce5da"],["verdure","Verdure","#141a14","#8ec78e","#f2ede6","#2d5a2d"],["coastal-mist","Coastal Mist","#16242a","#b0d0c5","#e8edf0","#2a4250"],["heritage-cedar","Heritage Cedar","#1f140e","#dba887","#f4ecdc","#5e382a"],["mineral-indigo","Mineral Indigo","#0f1e3a","#b5cce8","#efe9da","#15294a"],["wintergreen-tundra","Wintergreen Tundra","#14201e","#caddd8","#f0e8d8","#3d5848"],["vault-navy","Vault Navy","#0a1322","#b5cce8","#f2eee6","#0a1a30"],["federal-slate","Federal Slate","#131c26","#b8cce0","#eeede8","#152634"],["crimson-ledger","Crimson Ledger","#1f1414","#dba8b5","#f0eae0","#4e1e22"],["clinical-sage","Clinical Sage","#10231f","#c5ddd0","#f4f8f4","#2a5a52"],["sun-bleached-sand","Sun Bleached Sand","#2e1b14","#f0aa9d","#f5ecd8","#844538"],["petal-champagne","Petal Champagne","#2e1820","#e8c0cc","#f8f0ec","#5a3340"],["atelier-ochre","Atelier Ochre","#2a1b10","#e8b898","#f5efe3","#6a3823"],["workshop-graphite","Workshop Graphite","#14141a","#dcdce0","#eeeae2","#1f1f23"],["studio-aubergine","Studio Aubergine","#20141a","#d8bfd0","#f5f0ec","#2a1b28"],["onyx-plasma","Onyx Plasma","#0f0f1a","#c0b5e0","#f5f3f0","#10101d"]];
  function applyScheme(id) {
    const root = document.documentElement;
    if (id && SCHEMES.some((x) => x[0] === id)) root.dataset.scheme = id; else delete root.dataset.scheme;
    if (MODEL && top() === "result") renderDashboard();
    if (top() === "more") renderMore();
  }
  function schemePicker() {
    const cur = store.get("scheme", ""), dark = document.documentElement.dataset.themeResolved === "dark";
    return h("div", { class: "scheme-grid", role: "group", "aria-label": "Colour scheme" }, SCHEMES.map(([id, name, d1, d2, l1, l2]) =>
      h("button", { type: "button", class: "scheme", "aria-pressed": cur === id ? "true" : "false", onclick: () => { store.set("scheme", id); applyScheme(id); } },
        h("span", { class: "scheme-sw", "aria-hidden": "true" }, h("i", { style: "background:" + (dark ? d1 : l1) }), h("i", { style: "background:" + (dark ? d2 : l2) })), name)));
  }

  // ---- More: settings and app-wide tools
  function renderMore() {
    const box = $("#more-list");
    box.innerHTML = "";
    const theme = store.get("theme", null);
    const dark = document.documentElement.dataset.themeResolved === "dark";
    box.append(tile({ icon: dark ? "moon" : "sun", title: "Appearance", sub: "Light, dark, or follow the system",
      end: h("div", { class: "seg" }, [["light", "Light"], ["dark", "Dark"], [null, "System"]].map(([v, l]) => h("button", { type: "button", "aria-pressed": theme === v ? "true" : "false",
        onclick: () => { store.set("theme", v); applyTheme(v); } }, l))) }));
    box.append(h("div", { class: "tile scheme-tile" }, h("div", { class: "t-main" }, h("div", { class: "t-title" }, "Colour scheme"),
      h("div", { class: "t-sub" }, "Strength Radar's own, or one of the MoniForge schemes. Charts keep their colours.")), schemePicker()));
    if (!STATIC) {
      const cc = ((state.info && state.info.providers) || []).find((p) => p.name === "claude-code");
      const ccSw = h("input", { type: "checkbox", class: "switch", checked: claudeCodeOn(), "aria-label": "Use my local Claude Code login",
        onclick: (e) => e.stopPropagation(), onchange: (e) => { store.set("claudeCode", e.target.checked); renderMore(); } });
      box.append(tile({ icon: "info", title: "Use my local Claude Code login",
        sub: "Write benches with the claude command installed on this machine, on your Pro or Max limits. Off by default: other apps may not offer a claude.ai login, so llm-bench only runs your own Claude Code, and never to benchmark." +
          (cc && cc.available === false ? " Claude Code isn’t installed here." : ""),
        end: ccSw, onclick: () => { ccSw.checked = !ccSw.checked; ccSw.dispatchEvent(new Event("change")); } }));
    }
    box.append(tile({ icon: "display", title: "Stage mode", sub: "For the talk: larger type; ← and → step through the result (S)", onclick: () => setStage(true) }));
    const helpOn = document.documentElement.classList.contains("show-help");
    const sw = h("input", { type: "checkbox", class: "switch", checked: helpOn, "aria-label": "Show the help text", onchange: toggleHelp, onclick: (e) => e.stopPropagation() });
    box.append(tile({ icon: "info", title: "Help text", sub: "Explain each chart and table (?)", end: sw, onclick: () => { sw.checked = !sw.checked; toggleHelp(); } }));
    box.append(tile({ icon: "search", title: "Go to anything", sub: "Search cards, benches, models and tasks (⌘K)", onclick: openPalette }));
    if (!STATIC) box.append(tile({ icon: "layers", title: "Import run files", sub: "This app's run files, or bench-*.json from the Local AI Workbench", onclick: () => $("#import-file").click() }));
    box.append(tile({ icon: "grid", title: "Print the result", sub: "Every tab of the open result, on paper or as a PDF", onclick: printResult }));
    box.append(tile({ icon: "info", title: "About", sub: STATIC
      ? `Standalone report · generated ${STATIC.generated ? new Date(STATIC.generated).toLocaleString() : ""} · ${STATIC.runs.length} runs. Nothing is sent anywhere.`
      : `Runs are saved in ${(state.info && state.info.results_dir) || "results/"}. Everything runs on this machine.` }));
  }

  // ---------------------------------------------------------------- app-wide
  async function refreshMeta() { await loadRunsMeta(); if (top() === "runs") renderRuns(); }
  async function refreshAll() {
    await loadRunsMeta();
    await ensureLoaded();
    MODEL = null;
    if (["result", "runs", "home", "custom", "models"].includes(top())) renderCard(top());
  }
  function applyTheme(mode) {
    const root = document.documentElement;
    if (mode) root.dataset.theme = mode; else delete root.dataset.theme;
    const dark = mode ? mode === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
    root.dataset.themeResolved = dark ? "dark" : "light";
    if (MODEL && top() === "result") renderDashboard();
    if (top() === "more") renderMore();
  }
  function toggleHelp() {
    const on = !document.documentElement.classList.contains("show-help");
    document.documentElement.classList.toggle("show-help", on);
    store.set("help", on);
  }
  // print every tab of the result: open its card first, so the charts are drawn at full size
  function printResult() {
    if (top() !== "result") openCard("result");
    requestAnimationFrame(() => requestAnimationFrame(() => print()));
  }
  function toast(msg) {
    const t = h("div", { class: "toast", role: "status" }, msg);
    $("#toasts").append(t);
    setTimeout(() => { t.classList.add("out"); setTimeout(() => t.remove(), 350); }, 4500);
  }

  // ---- Stage mode: the result card fills the screen; ←/→ through the demo order
  function setStage(on) {
    state.stage = !!on;
    document.documentElement.classList.toggle("stage", state.stage);
    $("#stage-btn").setAttribute("aria-pressed", String(state.stage));
    if (state.stage) {
      if (top() !== "result") openCard("result");
      if (!STAGE_ORDER.includes(state.screen)) setScreen(STAGE_ORDER[0]); else renderDashboard();
      toast("Stage mode: ← and → step through the result, Esc leaves.");
    } else if (top() === "result") renderDashboard();
    renderStageHud();
  }
  function stageStep(d) {
    const i = STAGE_ORDER.indexOf(state.screen);
    const j = i < 0 ? 0 : Math.max(0, Math.min(STAGE_ORDER.length - 1, i + d));
    if (STAGE_ORDER[j] !== state.screen) setScreen(STAGE_ORDER[j]);
  }
  function renderStageHud() {
    const hud = $("#stage-hud");
    hud.hidden = !state.stage || top() !== "result";
    if (hud.hidden) return;
    hud.innerHTML = "";
    const i = STAGE_ORDER.indexOf(state.screen);
    hud.append(h("button", { type: "button", "aria-label": "Previous", disabled: i <= 0, onclick: () => stageStep(-1) }, "←"),
      ...STAGE_ORDER.map((id) => h("button", { type: "button", class: id === state.screen ? "on" : "", onclick: () => setScreen(id) }, SCREENS.find((s) => s.id === id).label)),
      h("button", { type: "button", "aria-label": "Next", disabled: i >= STAGE_ORDER.length - 1, onclick: () => stageStep(1) }, "→"),
      h("span", { class: "hud-hint" }, "Esc to leave"));
  }

  // ---- ⌘K: go to any card, bench, model or task, or run an action
  function paletteItems() {
    const it = [];
    const add = (label, kind, ic, run) => it.push({ label, kind, icon: ic, run });
    add("Home", "Card", "home", () => setStack(["home"]));
    if (!STATIC) {
      add("Benches", "Card", "list", () => setStack(["home", "benches"]));
      add("Create new bench", "Card", "plus", () => setStack(["home", "benches", "newbench"]));
      for (const p of infoProfiles()) add(p.name || p.id, `Bench · ${p.tasks} tasks`, "list", () => { setLibProfile(p.id); setStack(["home", "benches", "bench"]); });
      add("Run a bench", "Card", "play", () => setStack(["home", "run"]));
      if (state.active || state.lastFinished) add("Running", "Card", "play", () => setStack(["home", "running"]));
    }
    add("Your runs", "Card", "clock", () => setStack(["home", "runs"]));
    add("Custom view", "Card", "layers", () => setStack(["home", "runs", "custom"]));
    for (const s of SCREENS) add(`${s.label}: ${s.title}`, "Result", s.icon, () => { if (top() === "result") setScreen(s.id); else { state.screen = s.id; openCard("result"); } });
    add("More", "Card", "more", () => setStack(["home", "more"]));
    const dark = document.documentElement.dataset.themeResolved === "dark";
    add(state.stage ? "Leave Stage mode" : "Stage mode", "Action · S", "display", () => setStage(!state.stage));
    add(`Switch to the ${dark ? "light" : "dark"} theme`, "Action", dark ? "sun" : "moon", () => { const v = dark ? "light" : "dark"; store.set("theme", v); applyTheme(v); });
    add((document.documentElement.classList.contains("show-help") ? "Hide" : "Show") + " the help text", "Action · ?", "info", toggleHelp);
    add("Print the result", "Action", "grid", printResult);
    if (MODEL && MODEL.results.length) {
      for (const c of CONFIGS) add((state.compare.includes(c.key) ? "Stop comparing " : "Compare ") + cfgLabel(c, true), pct(c.stats.acc), "bars", () => toggleCompare(c.key));
      for (const id of MODEL.tasks.keys()) add("Answers to " + id, "Task", "grid", () => {
        if (top() === "result") setScreen("answers"); else { state.screen = "answers"; openCard("result"); }
        openQuickLook(id);
      });
    }
    return it;
  }
  function openPalette() {
    const dlg = $("#palette");
    if (dlg.open) { dlg.close(); return; }
    closePop();
    dlg.innerHTML = "";
    const input = h("input", { type: "text", class: "pal-input", placeholder: "Go to a card, bench, model or task…", "aria-label": "Search", spellcheck: "false", autocomplete: "off" });
    const list = h("div", { class: "pal-list", role: "listbox" });
    const items = paletteItems();
    let sel = 0, shown = [];
    const run = (it) => { dlg.close(); it.run(); };
    const draw = () => {
      const words = input.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
      shown = items.filter((it) => words.every((w) => (it.label + " " + it.kind).toLowerCase().includes(w))).slice(0, 60);
      sel = Math.max(0, Math.min(sel, shown.length - 1));
      list.innerHTML = "";
      if (!shown.length) list.append(h("div", { class: "pal-empty" }, "Nothing matches."));
      shown.forEach((it, i) => list.append(h("div", { class: "pal-item" + (i === sel ? " sel" : ""), role: "option", "aria-selected": i === sel ? "true" : "false",
        onmousemove: () => { if (sel !== i) { sel = i; draw(); } }, onclick: () => run(it) },
        it.icon ? icon(it.icon) : null, h("span", null, it.label), h("span", { class: "kind" }, it.kind))));
      const cur = list.children[sel];
      if (cur && cur.scrollIntoView) cur.scrollIntoView({ block: "nearest" });
    };
    input.oninput = () => { sel = 0; draw(); };
    input.onkeydown = (e) => {
      if (e.key === "ArrowDown") { e.preventDefault(); sel = Math.min(shown.length - 1, sel + 1); draw(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); sel = Math.max(0, sel - 1); draw(); }
      else if (e.key === "Enter") { e.preventDefault(); if (shown[sel]) run(shown[sel]); }
    };
    dlg.append(input, list);
    draw();
    dlg.showModal();
    input.focus();
  }

  // ---- keyboard: shortcuts never take keys from fields, sliders or open dialogs
  function onKey(e) {
    const t = e.target;
    const typing = t && (t.isContentEditable || /^(INPUT|SELECT|TEXTAREA)$/.test(t.tagName));
    const dialogOpen = !!document.querySelector("dialog[open]");
    const mod = e.metaKey || e.ctrlKey;
    if (mod && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "k") { e.preventDefault(); openPalette(); return; }
    if (mod && e.key === "Enter" && top() === "run" && !dialogOpen) { e.preventDefault(); $("#run-form").requestSubmit(); return; }
    if (e.key === "Escape") {
      if (POP.el) { closePop(); e.preventDefault(); return; }
      if (dialogOpen || typing) return;
      if (state.stage) setStage(false); else back();
      return;
    }
    if (typing || dialogOpen || mod || e.altKey) return;
    if (e.key === "s" || e.key === "S") { e.preventDefault(); setStage(!state.stage); }
    else if (e.key === "?") { e.preventDefault(); toggleHelp(); if (top() === "more") renderMore(); }
    else if (state.stage && top() === "result" && (e.key === "ArrowRight" || e.key === "ArrowLeft")) { e.preventDefault(); stageStep(e.key === "ArrowRight" ? 1 : -1); }
  }

  // ---- drag a task file onto a bench (or a level) to add its tasks
  function wireDrop() {
    const overlay = $("#drop-overlay");
    const files = (e) => !!e.dataTransfer && [...(e.dataTransfer.types || [])].includes("Files");
    const can = () => !STATIC && (top() === "bench" || top() === "level") && lib.data && lib.data.writable;
    let depth = 0;
    addEventListener("dragenter", (e) => { if (!files(e) || !can()) return; depth++; overlay.hidden = false; });
    addEventListener("dragleave", (e) => { if (!files(e)) return; depth = Math.max(0, depth - 1); if (!depth) overlay.hidden = true; });
    addEventListener("dragover", (e) => { if (files(e) && can()) e.preventDefault(); });
    addEventListener("drop", async (e) => {
      if (!files(e) || !can()) return;
      e.preventDefault();
      depth = 0; overlay.hidden = true;
      const f = e.dataTransfer.files[0];
      if (f) openAddTasks(4, await f.text(), top() === "level" ? { level: state.level } : {});
    });
  }

  async function boot() {
    for (const el of $$("[data-icon]")) el.prepend(icon(el.dataset.icon));
    for (const el of $$(".cv")) el.tabIndex = -1;
    applyTheme(store.get("theme", null));
    applyScheme(store.get("scheme", ""));
    matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => applyTheme(store.get("theme", null)));
    if (store.get("help", false)) document.documentElement.classList.add("show-help");
    for (const b of $$("[data-back]")) b.onclick = back;
    for (const b of $$("#dock [data-tab]")) b.onclick = () => setStack(b.dataset.tab === "home" ? ["home"] : ["home", b.dataset.tab]);
    $("#dock-main").onclick = () => {
      const m = $("#dock-main").dataset.mode;
      if (m === "start") $("#run-form").requestSubmit();
      else if (m === "create") $("#nb-form").requestSubmit();
      else if (m === "app") $("#na-form").requestSubmit();
      else if (m === "running") setStack(["home", "running"]);
      else setStack(["home", "run"]);
    };
    $("#stage-btn").onclick = () => setStage(!state.stage);
    if (STATIC) $("#refine-btn").hidden = true; else $("#refine-btn").onclick = openRefine;
    $("#filters-btn").onclick = (e) => openPop($("#filter-pop"), e.currentTarget, null, "filters");
    $("#cols-btn").onclick = (e) => openPop($("#menu-pop"), e.currentTarget, renderColsMenu, "cols");
    $("#pareto-toggle").onclick = () => {
      const table = ($("#pareto-box").hidden = !$("#pareto-box").hidden);
      $("#pareto-table").hidden = !table;
      $("#pareto-toggle").textContent = table ? "Show as chart" : "Show as table";
    };
    $("#models-next").onclick = () => openCard("result");
    $("#lv-add").onclick = () => openTaskEditor(null, false, { level: state.level });
    $("#lv-import").onclick = () => openAddTasks(3, "", { level: state.level });
    $("#lv-draft").onclick = () => openAddTasks(1, "", { level: state.level });
    $("#lv-next").onclick = () => {
      const levels = libLevels(), next = levels[levels.indexOf(state.level) + 1];
      if (next != null) { state.level = next; renderLevel(); $('.cv[data-card="level"] .cv-body').scrollTop = 0; try { history.replaceState(null, "", "#" + routeOf("level")); } catch (e) { /* file URL */ } }
    };
    $("#lv-done").onclick = () => { toast(`${profileLabel(lib.profile)}: ${lib.data ? lib.data.tasks.length : 0} tasks.`); setStack(["home", "benches"]); };
    $("#runs-menu").onclick = (e) => openMenu(e.currentTarget, [
      STATIC ? null : ["Import run files…", () => $("#import-file").click()],
      STATIC ? null : ["Download a report of the ticked runs", () => {
        const ids = [...state.selectedRuns];
        if (!ids.length) { alert("Tick at least one run in Custom view, or open one."); return; }
        location.href = "/api/report?ids=" + ids.join(",");
      }],
      ["Print the open result", printResult],
    ], "runs");
    const ql = $("#quicklook");
    ql.addEventListener("keydown", (e) => {
      if ((e.key === "ArrowDown" || e.key === "ArrowUp") && state.matrixSel) { e.preventDefault(); quickLookStep(e.key === "ArrowDown" ? 1 : -1); }
    });
    ql.addEventListener("close", () => { state.matrixSel = null; for (const td of $$(".matrix td.sel")) td.classList.remove("sel"); });
    for (const dlg of [ql, $("#palette")]) dlg.addEventListener("click", (e) => { if (e.target === dlg) dlg.close(); }); // click outside closes
    document.addEventListener("keydown", onKey);
    addEventListener("hashchange", () => { if (location.hash.slice(1) !== routeOf(top())) go(location.hash.slice(1)); });
    // print every result tab: draw them all first, so no chart is 0 × 0
    addEventListener("beforeprint", () => {
      document.documentElement.classList.add("print-all");
      if (top() !== "result") openCard("result"); // draws every tab, since print-all is set
      else if (MODEL) { chartDefaults(); renderScreen(); }
    });
    addEventListener("afterprint", () => { document.documentElement.classList.remove("print-all"); if (top() === "result") renderDashboard(); });

    if (STATIC) {
      $('#dock [data-tab="benches"]').hidden = true;
      applyCategories(STATIC.categories);
      if (STATIC.profiles) Object.assign(PROFILE_NAME, STATIC.profiles);
    } else {
      try { state.info = await api("/api/info"); } catch (e) { /* server not reachable */ }
      if (state.info) applyInfo();
      await loadOllamaSizes();
      if (state.info && state.info.active) {
        const a = state.info.active;
        state.active = { id: a.id, name: a.name, done: (a.results || []).length, total: a.total };
        state.feed = (a.results || []).slice(-200);
        resetLanes();
        for (const r of a.results || []) addToLanes(r);
      }
      // run form wiring
      for (const b of $$("#where-seg button")) b.onclick = () => selectKind(b.dataset.kind);
      const sel = $("#provider-select");
      sel.onchange = () => selectProvider(sel.value);
      $("#or-free").onchange = loadModels;
      $("#p-key").onchange = loadModels;
      $("#p-url").onchange = loadModels;
      const addModel = () => {
        const id = $("#model-add").value.trim();
        if (!id) return;
        runForm.manual = runForm.manual || [];
        if (!runForm.manual.includes(id) && !runForm.models.some((m) => m.id === id)) runForm.manual.push(id);
        runForm.selected.add(id);
        $("#model-add").value = "";
        renderModelList();
      };
      $("#model-add-btn").onclick = addModel;
      $("#model-add").onkeydown = (e) => { if (e.key === "Enter") { e.preventDefault(); addModel(); } };
      $("#model-search").oninput = renderModelList;
      for (const b of $$(".presets button")) b.onclick = () => {
        const [a, z] = b.dataset.levels === "all" ? [1, 99] : b.dataset.levels.split("-").map(Number);
        const all = runLevels().levels;
        runForm.levels = new Set(all.filter((l) => l >= a && l <= (z || a)));
        runForm.allLevels = all.every((l) => runForm.levels.has(l));
        renderLevelChips(); updateEstimate();
      };
      $("#run-form").addEventListener("input", updateEstimate);
      $("#run-form").addEventListener("submit", startRun);
      $("#import-file").onchange = async (e) => {
        const files = [...e.target.files];
        let ok = 0;
        for (const f of files) {
          try {
            const meta = await api("/api/import?name=" + encodeURIComponent(f.name.replace(/\.json$/i, "")), { method: "POST", body: await f.text() });
            state.selectedRuns.add(meta.id); ok++;
          } catch (ex) { alert(`${f.name}: ${ex.message}`); }
        }
        e.target.value = "";
        if (ok) { selectionChanged(); await refreshAll(); toast(`Imported ${ok} run${ok === 1 ? "" : "s"}.`); }
      };
      wireLibrary();
      wireNewBench();
      wireApps();
      wireDrop();
      connectEvents();
    }

    await loadRunsMeta();
    await ensureLoaded();
    go((location.hash || "").slice(1) || "home");
  }

  // test hook for automated checks
  window.__bench = { state, buildModel: () => buildModel(), stats, configsOf, go, openCard, setStack, back, top, simulate: handleEvent };
  boot().catch((e) => {
    console.error(e);
    const empty = $("#dash-empty");
    empty.hidden = false; empty.textContent = "Could not start the dashboard: " + e.message;
  });
})();
