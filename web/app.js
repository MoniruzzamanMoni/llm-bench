/* llm-bench dashboard.
 * Works in two modes:
 *  - served by `llm-bench serve`: talks to the JSON API, can start runs;
 *  - as an exported report: window.BENCH_STATIC holds the runs, no server.
 */
(function () {
  "use strict";

  const STATIC = window.BENCH_STATIC || null;
  const CATS = ["count", "reverse", "math", "sort", "logic", "json", "tool", "extract", "format", "convert"];
  const CAT_LABEL = {
    count: "Counting", reverse: "String ops", math: "Arithmetic", sort: "Sorting", logic: "Logic",
    json: "JSON output", tool: "Tool use", extract: "Extraction", format: "Formatting", convert: "Conversion",
  };
  const LEVELS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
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
    for (const kid of kids.flat()) {
      if (kid == null || kid === false) continue;
      el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
    }
    return el;
  }
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const pct = (x) => (x == null || isNaN(x) ? "–" : Math.round(x * 100) + "%");
  const secs = (x) => (x == null || isNaN(x) ? "–" : x < 10 ? x.toFixed(1) + "s" : Math.round(x) + "s");
  const num = (x, d = 0) => (x == null || isNaN(x) ? "–" : x.toFixed(d));
  // CSS variables for charts; values built with color-mix() are resolved to rgb() so canvas can use them
  let probe = null;
  const css = (name) => {
    const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    if (!/\(/.test(v) || /^(rgb|hsl)a?\(/.test(v) || name === "--font") return v;
    if (!probe) { probe = document.createElement("span"); probe.style.display = "none"; document.body.append(probe); }
    probe.style.color = ""; probe.style.color = v;
    return getComputedStyle(probe).color || v;
  };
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
  function median(a) {
    if (!a.length) return null;
    const s = [...a].sort((x, y) => x - y), m = s.length >> 1;
    return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
  }

  // ---------------------------------------------------------------- state
  const state = {
    view: "dashboard",
    runsMeta: [],               // list from the server
    loaded: new Map(),          // runId -> full run file
    selectedRuns: new Set(store.get("selectedRuns", [])),
    filters: { levels: new Set(), cats: new Set(CATS), modes: new Set(), variants: new Set(), common: false },
    compare: [],                // config keys in comparison, in the order added
    slots: new Map(),           // config key -> colour slot 1..8 (follows the entity)
    sort: { key: "acc", asc: false },
    focus: null,
    matrixSel: null,
    explorer: { q: "", result: "all", config: "", limit: 30 },
    section: store.get("section", "overview"),
    charts: {},
    info: null,
    active: null,               // live run meta
  };

  // ---------------------------------------------------------------- data model
  const cfgKey = (r) => [r.provider || "ollama", r.model, r.mode || "default", r.variant || "plain"].join("|");
  function cfgLabel(c, short) {
    const think = c.mode === "on" ? "thinking" : c.mode === "off" ? "no thinking" : "default thinking";
    const prompt = c.variant === "example" ? "example" : "plain";
    return short ? `${c.model} · ${c.mode} · ${prompt}` : `${c.model} · ${think} · ${prompt} prompt`;
  }

  function buildModel() {
    const tasks = new Map();
    const results = [];
    const runs = [];
    for (const id of state.selectedRuns) {
      const run = state.loaded.get(id);
      if (!run) continue;
      runs.push(run);
      for (const t of run.tasks || []) tasks.set(t.id, t);
      for (const r of run.results || []) {
        const t = tasks.get(r.task_id) || {};
        results.push(Object.assign({}, r, {
          run_id: run.id, run_name: run.name,
          level: r.level || t.level || 0, category: r.category || t.category || "other",
          provider: r.provider || run.provider || "ollama", variant: r.variant || "plain", mode: r.mode || "default",
        }));
      }
    }
    return { tasks, results, runs };
  }

  function stats(rows) {
    const s = { attempted: 0, passed: 0, errors: 0, skipped: 0, capHits: 0, secs: [], tok: 0, genSec: 0, tokCount: 0,
      byCat: {}, byLevel: {}, sources: new Set() };
    for (const r of rows) {
      if (r.skipped) { s.skipped++; continue; }
      // Errors (rate limits, timeouts, requests never sent) are not answers:
      // they are counted separately and left out of every pass rate.
      if (r.error) { s.errors++; continue; }
      s.attempted++;
      if (r.pass) s.passed++;
      if (/token cap/.test(r.reason || "")) s.capHits++;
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
    s.avgSec = s.secs.length ? s.secs.reduce((a, b) => a + b, 0) / s.secs.length : null;
    s.medSec = median(s.secs);
    s.avgTok = s.tokCount ? s.tok / s.tokCount : null;
    s.tps = s.genSec > 0 ? s.tok / s.genSec : null;
    s.levels = Object.keys(s.byLevel).map(Number).sort((a, b) => a - b);
    return s;
  }

  function filtered(model) {
    const f = state.filters;
    let rows = model.results.filter((r) =>
      (f.levels.size === 0 || f.levels.has(r.level)) && f.cats.has(r.category) &&
      (f.modes.size === 0 || f.modes.has(r.mode)) && (f.variants.size === 0 || f.variants.has(r.variant)));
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
      if (!map.has(k)) map.set(k, { key: k, provider: r.provider, model: r.model, mode: r.mode, variant: r.variant, rows: [] });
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
    renderDashboard();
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
    Chart.defaults.font.size = 12;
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
  }
  function draw(id, config) {
    if (!window.Chart) return;
    if (state.charts[id]) state.charts[id].destroy();
    const el = document.getElementById(id);
    if (!el) return;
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

  function renderDashboard() {
    if (!MODEL) MODEL = buildModel();
    const empty = $("#dash-empty"), body = $("#dash-body");
    renderFilters();
    if (!MODEL.results.length) {
      body.hidden = true; empty.hidden = false;
      empty.innerHTML = STATIC
        ? "This report contains no results."
        : "No runs selected yet. Start one under <b>New run</b>, or pick saved runs under <b>Saved runs</b>.";
      return;
    }
    empty.hidden = true; body.hidden = false;
    const rows = filtered(MODEL);
    CONFIGS = configsOf(rows);
    // keep the comparison valid
    const keys = new Set(CONFIGS.map((c) => c.key));
    state.compare = state.compare.filter((k) => keys.has(k));
    for (const k of [...state.slots.keys()]) if (!state.compare.includes(k)) state.slots.delete(k);
    if (!state.compare.length) {
      // default: the best four among configurations that ran at least half as many tasks as the widest one
      const most = Math.max(...CONFIGS.map((c) => c.stats.attempted));
      for (const c of CONFIGS.filter((x) => x.stats.attempted >= most / 2).slice(0, 4)) { state.compare.push(c.key); slotFor(c.key); }
    }
    if (!state.focus || !keys.has(state.focus)) state.focus = CONFIGS[0] && CONFIGS[0].key;

    chartDefaults();
    renderKpis(rows);
    renderLeaderboard();
    renderCompareChips();
    renderRadar();
    renderLevels();
    renderScatter();
    renderSpeed();
    renderCatHeat();
    renderFocus();
    renderEffects(rows);
    renderMatrix(rows);
    renderExplorer(rows);
  }

  function renderFilters() {
    const box = $("#filters");
    box.innerHTML = "";
    const all = MODEL.results;
    const present = { levels: new Set(all.map((r) => r.level)), modes: new Set(all.map((r) => r.mode)), variants: new Set(all.map((r) => r.variant)) };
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
    const ct = h("div", { class: "filter-group" }, h("span", { class: "filter-label" }, "Categories"),
      chip("All", f.cats.size === CATS.length, () => { CATS.forEach((c) => f.cats.add(c)); rerender(); }),
      CATS.map((c) => chip(CAT_LABEL[c], f.cats.has(c) && f.cats.size !== CATS.length, () => {
        if (f.cats.size === CATS.length) { f.cats.clear(); f.cats.add(c); }
        else { f.cats.has(c) ? f.cats.delete(c) : f.cats.add(c); if (!f.cats.size) CATS.forEach((x) => f.cats.add(x)); }
        rerender();
      })));
    const cm = h("div", { class: "filter-group" },
      chip("Common tasks only", f.common, () => { f.common = !f.common; rerender(); }, false,
        "Score every configuration on the same tasks: only tasks that all of them ran"));
    box.append(lv, md, vr, ct, cm);
    syncFilterButton();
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
      tile("Best accuracy", best ? pct(best.stats.acc) : "–", best ? cfgLabel(best, true) : ""),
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
    { key: "cap", label: "Cap hits", num: true, sort: (c) => c.stats.capHits },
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
  function renderLeaderboard() {
    const t = $("#leaderboard");
    t.innerHTML = "";
    const col = COLS.find((c) => c.key === state.sort.key) || COLS[1];
    const list = [...CONFIGS].sort((a, b) => {
      const x = col.sort(a), y = col.sort(b);
      const d = typeof x === "string" ? x.localeCompare(y) : x - y;
      return state.sort.asc ? d : -d;
    });
    const head = h("tr", null, COLS.map((c) => h("th", {
      title: c.title || null,
      class: ["sortable", c.num ? "num" : "", state.sort.key === c.key ? "sorted" : "", state.sort.key === c.key && state.sort.asc ? "asc" : ""].join(" "),
      onclick: () => { state.sort = { key: c.key, asc: state.sort.key === c.key ? !state.sort.asc : c.key === "name" || c.key === "avg" || c.key === "med" || c.key === "tok" || c.key === "err" || c.key === "cap" }; renderLeaderboard(); },
    }, c.label)));
    const body = h("tbody");
    for (const c of list) {
      const s = c.stats, on = state.compare.includes(c.key);
      const sw = h("span", { class: "swatch" + (on ? "" : " none"), style: on ? `background:${colorOf(c.key)}` : "" });
      const tr = h("tr", { class: "selectable", onclick: () => toggleCompare(c.key), title: on ? "Remove from comparison" : "Add to comparison" },
        h("td", null, sw, h("b", null, c.model),
          h("span", { class: "tag" }, c.mode === "on" ? "thinking" : c.mode === "off" ? "no thinking" : "default"),
          h("span", { class: "tag" }, c.variant),
          c.provider !== "ollama" ? h("span", { class: "tag" }, c.provider) : null),
        h("td", null, h("div", { class: "bar-cell" }, h("div", { class: "bar-track" }, h("div", { class: "bar-fill", style: `width:${(s.acc || 0) * 100}%` })), h("b", null, pct(s.acc)))),
        h("td", { class: "num" }, `${s.passed}/${s.attempted}`),
        h("td", null, levelSpan(s.levels)),
        h("td", { class: "num" }, secs(s.avgSec)),
        h("td", { class: "num" }, secs(s.medSec)),
        h("td", { class: "num" }, num(s.avgTok)),
        h("td", { class: "num", title: s.sources.has("wall") ? "includes end-to-end estimates (network or a server-reported time that was impossible)" : "" },
          num(s.tps, 1) + (s.sources.has("wall") ? "*" : "")),
        h("td", { class: "num" + (s.errors ? " bad" : "") }, s.errors),
        h("td", { class: "num" + (s.capHits ? " bad" : "") }, s.capHits),
      );
      body.append(tr);
    }
    t.append(h("thead", null, head), body);
  }

  function renderCompareChips() {
    const box = $("#compare-chips");
    box.innerHTML = "";
    for (const k of state.compare) {
      const c = CONFIGS.find((x) => x.key === k);
      if (!c) continue;
      box.append(h("span", { class: "compare-chip" },
        h("span", { class: "swatch", style: `background:${colorOf(k)}` }), cfgLabel(c, true),
        h("button", { type: "button", title: "Remove", "aria-label": "Remove " + cfgLabel(c, true), onclick: () => toggleCompare(k) }, "×")));
    }
  }

  const compared = () => state.compare.map((k) => CONFIGS.find((c) => c.key === k)).filter(Boolean);

  function renderRadar() {
    const cats = CATS.filter((c) => state.filters.cats.has(c));
    const datasets = compared().map((c) => {
      const col = colorOf(c.key);
      return {
        label: cfgLabel(c, true),
        data: cats.map((k) => { const v = c.stats.byCat[k]; return v ? Math.round((v.p / v.n) * 100) : null; }),
        borderColor: col, backgroundColor: alpha(col, 0.08), borderWidth: 2,
        pointBackgroundColor: col, pointBorderColor: css("--surface"), pointBorderWidth: 2, pointRadius: 4, pointHoverRadius: 6,
        _cfg: c,
      };
    });
    draw("chart-radar", {
      type: "radar",
      data: { labels: cats.map((c) => CAT_LABEL[c]), datasets },
      options: {
        maintainAspectRatio: false,
        scales: { r: { min: 0, max: 100, ticks: { stepSize: 25, backdropColor: "transparent", color: css("--muted"), callback: (v) => (v === 100 ? "" : v + "%") },
          grid: { color: css("--grid") }, angleLines: { color: css("--grid") }, pointLabels: { color: css("--ink-2"), font: { size: 12 } } } },
        plugins: {
          legend: { position: "bottom" },
          tooltip: { callbacks: { label: (ctx) => {
            const c = ctx.dataset._cfg, cat = cats[ctx.dataIndex], v = c.stats.byCat[cat];
            return v ? `${ctx.dataset.label}: ${Math.round((v.p / v.n) * 100)}% (${v.p}/${v.n})` : `${ctx.dataset.label}: not run`;
          } } },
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
    const cats = CATS.filter((c) => state.filters.cats.has(c));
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
    return /^not run/.test(e) ? "not sent: model stayed busy" : /rate-limited upstream|rate-limited by its provider/.test(e) ? "rate-limited by the model's provider"
      : /daily request limit/.test(e) ? "daily limit reached" : /status 429|Rate limit/i.test(e) ? "rate limit"
      : /timeout/.test(e) ? "timeout" : /status 5\d\d|Provider returned error/.test(e) ? "provider error" : "request error";
  }
  const BUSY_HINT = "Free OpenRouter models are shared by everyone, so the company hosting a model sometimes refuses requests for a while. " +
    "This is not your account limit and those requests are not scored. Resume the run later to fill the gaps, choose a less busy free model, " +
    "or add your own key for that provider under OpenRouter → Settings → Integrations.";

  function renderFocus() {
    const sel = $("#focus-select");
    sel.innerHTML = "";
    for (const c of CONFIGS) sel.append(h("option", { value: c.key, selected: c.key === state.focus }, cfgLabel(c, true)));
    sel.onchange = () => { state.focus = sel.value; renderFocus(); };
    const c = CONFIGS.find((x) => x.key === state.focus);
    const box = $("#heat-catlevel");
    box.innerHTML = "";
    if (!c) return;
    const levels = LEVELS.filter((l) => c.stats.byLevel[l]);
    const cats = CATS.filter((k) => state.filters.cats.has(k));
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
    box.append(t, seqLegend("failed", "passed"));

    // failure reasons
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
    const rb = $("#fail-reasons");
    rb.innerHTML = "";
    if (errors.size) {
      const n = [...errors.values()].reduce((a, b) => a + b, 0);
      rb.append(h("p", { class: "sub" }, `${n} request${n === 1 ? "" : "s"} ended in an error and ${n === 1 ? "is" : "are"} not counted as wrong answers:`));
      for (const [kind, k] of [...errors.entries()].sort((a, b) => b[1] - a[1])) rb.append(h("div", { class: "reason-row" }, h("span", null, kind), h("span"), h("span", { class: "num" }, k)));
      rb.append(h("hr", { style: "border:0;border-top:1px solid var(--grid);margin:10px 0" }));
    }
    const total = [...reasons.values()].reduce((a, b) => a + b, 0);
    if (!total) { rb.append(h("p", { class: "muted" }, "No wrong answers in the filtered tasks.")); return; }
    const byCat = CATS.map((k) => ({ k, v: c.stats.byCat[k] })).filter((x) => x.v && x.v.p < x.v.n).sort((a, b) => (b.v.n - b.v.p) - (a.v.n - a.v.p));
    rb.append(h("p", { class: "sub" }, `${total} failed answer${total === 1 ? "" : "s"} out of ${c.stats.attempted}.`));
    for (const [why, n] of [...reasons.entries()].sort((a, b) => b[1] - a[1])) {
      rb.append(h("div", { class: "reason-row" }, h("span", null, why),
        h("div", { class: "bar-track" }, h("div", { class: "bar-fill", style: `width:${(n / total) * 100}%` })), h("span", { class: "num" }, n)));
    }
    if (byCat.length) rb.append(h("p", { class: "sub", style: "margin-top:12px" }, "Most failures: " +
      byCat.slice(0, 3).map((x) => `${CAT_LABEL[x.k]} (${x.v.n - x.v.p})`).join(", ") + "."));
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
    const cats = CATS.filter((c) => state.filters.cats.has(c));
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
          const td = h("td", { class: cls + sel, style: cls ? "" : `background:var(--seq-${ok === rs.length ? 6 : ok ? 3 : 1})`,
            onclick: () => { state.matrixSel = { task: id }; renderMatrix(rows); } });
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

    const det = $("#task-detail");
    if (!state.matrixSel) { det.hidden = true; return; }
    const id = state.matrixSel.task, ti = info(id);
    if (det.hidden) det.scrollTop = 0;
    det.hidden = false;
    det.innerHTML = "";
    det.append(h("div", { class: "card-head" }, h("div", null, h("h2", null, `${id} · ${CAT_LABEL[ti.category] || ""} · level ${ti.level}`)),
      h("button", { type: "button", id: "detail-close", onclick: () => closeTask() }, "Close")),
      h("div", { class: "prompt" }, ti.prompt || "(prompt not stored)"));
    const tt = h("table", { class: "grid compact" });
    tt.append(h("thead", null, h("tr", null, ["Configuration", "Run", "Result", "Answer", "Time", "Tokens"].map((x) => h("th", null, x)))));
    const tbb = h("tbody");
    for (const c of CONFIGS) {
      for (const r of cellRows.get(c.key + "§" + id) || []) {
        tbb.append(h("tr", null, h("td", null, cfgLabel(c, true)), h("td", { class: "num" }, r.run),
          h("td", { class: r.error ? "bad" : r.pass ? "ok" : "bad" }, r.error ? "error" : r.pass ? "✓ pass" : "✗ " + (r.reason || "fail")),
          h("td", { class: "wrap mono" }, r.error || r.response || "(empty)"),
          h("td", { class: "num" }, secs(r.seconds)), h("td", { class: "num" }, r.completion_tokens)));
      }
    }
    tt.append(tbb);
    det.append(h("div", { class: "table-wrap" }, tt));
  }

  function openTask(id) { state.matrixSel = { task: id }; renderMatrix(filtered(MODEL)); const b = $("#detail-close"); if (b) b.focus(); }
  function closeTask() { if (!state.matrixSel) return; state.matrixSel = null; renderMatrix(filtered(MODEL)); }

  // ---------------------------------------------------------------- sections, filters panel, colour schemes
  const SECTIONS = ["overview", "charts", "categories", "effects", "tasks", "responses"];
  function showSection(sec, focus) {
    if (!SECTIONS.includes(sec)) sec = "overview";
    state.section = sec; store.set("section", sec);
    for (const b of $$("#dash-sections [data-sec]")) {
      const on = b.dataset.sec === sec;
      b.setAttribute("aria-selected", on ? "true" : "false"); b.tabIndex = on ? 0 : -1;
      if (on && focus) b.focus();
    }
    for (const d of $$("#dash-body .dsec")) d.hidden = d.dataset.sec !== sec;
    // charts drawn while hidden have no size yet
    requestAnimationFrame(() => Object.values(state.charts || {}).forEach((c) => c && c.resize && c.resize()));
  }
  function filterCount() {
    const f = state.filters;
    return (f.levels.size ? 1 : 0) + (f.modes.size ? 1 : 0) + (f.variants.size ? 1 : 0) + (f.cats.size !== CATS.length ? 1 : 0) + (f.common ? 1 : 0);
  }
  function syncFilterButton() {
    const n = filterCount(), b = $("#filters-count");
    b.hidden = !n; b.textContent = n;
    $("#filters-btn").title = n ? `${n} filter${n > 1 ? "s" : ""} active` : "No filters active";
  }
  const PALETTES = [["verdure","Verdure","#141a14","#8ec78e","#f2ede6","#2d5a2d"],["coastal-mist","Coastal Mist","#16242a","#b0d0c5","#e8edf0","#2a4250"],["heritage-cedar","Heritage Cedar","#1f140e","#dba887","#f4ecdc","#5e382a"],["mineral-indigo","Mineral Indigo","#0f1e3a","#b5cce8","#efe9da","#15294a"],["wintergreen-tundra","Wintergreen Tundra","#14201e","#caddd8","#f0e8d8","#3d5848"],["vault-navy","Vault Navy","#0a1322","#b5cce8","#f2eee6","#0a1a30"],["federal-slate","Federal Slate","#131c26","#b8cce0","#eeede8","#152634"],["crimson-ledger","Crimson Ledger","#1f1414","#dba8b5","#f0eae0","#4e1e22"],["clinical-sage","Clinical Sage","#10231f","#c5ddd0","#f4f8f4","#2a5a52"],["sun-bleached-sand","Sun Bleached Sand","#2e1b14","#f0aa9d","#f5ecd8","#844538"],["petal-champagne","Petal Champagne","#2e1820","#e8c0cc","#f8f0ec","#5a3340"],["atelier-ochre","Atelier Ochre","#2a1b10","#e8b898","#f5efe3","#6a3823"],["workshop-graphite","Workshop Graphite","#14141a","#dcdce0","#eeeae2","#1f1f23"],["studio-aubergine","Studio Aubergine","#20141a","#d8bfd0","#f5f0ec","#2a1b28"],["onyx-plasma","Onyx Plasma","#0f0f1a","#c0b5e0","#f5f3f0","#10101d"]];
  function scheme() { const r = document.documentElement; return { palette: r.dataset.palette || "verdure", mode: r.dataset.theme || "dark" }; }
  function setScheme(palette, mode) {
    const r = document.documentElement;
    r.dataset.palette = palette; r.dataset.theme = mode; r.dataset.themeResolved = mode;
    store.set("scheme", palette + "-" + mode);
    renderThemePop();
    if (MODEL && state.view === "dashboard") renderDashboard();
  }
  function renderThemePop() {
    const pop = $("#theme-pop"), cur = scheme();
    pop.innerHTML = "";
    pop.append(h("h3", null, "Colour scheme"),
      h("div", { class: "tp-mode", role: "group", "aria-label": "Light or dark" },
        ["light", "dark"].map((m) => h("button", { type: "button", "aria-pressed": cur.mode === m ? "true" : "false", onclick: () => setScheme(cur.palette, m) }, m === "light" ? "Light" : "Dark"))),
      h("div", { class: "tp-grid" }, PALETTES.map(([id, name, d1, d2, l1, l2]) => h("button", { type: "button", "aria-pressed": cur.palette === id ? "true" : "false", onclick: () => setScheme(id, cur.mode) },
        h("span", { class: "tp-sw", "aria-hidden": "true" }, [d1, d2, l1, l2].map((c) => h("i", { style: "background:" + c }))), name))));
  }

  function renderExplorer(rows) {
    const ex = state.explorer;
    const ctl = $("#explorer-controls");
    if (!ctl.dataset.ready) {
      ctl.dataset.ready = "1";
      ctl.append(
        h("input", { type: "search", placeholder: "Search answers, tasks, models…", id: "ex-q", oninput: (e) => { ex.q = e.target.value; ex.limit = 30; renderExplorer(filtered(MODEL)); } }),
        h("select", { id: "ex-result", onchange: (e) => { ex.result = e.target.value; ex.limit = 30; renderExplorer(filtered(MODEL)); } },
          h("option", { value: "all" }, "All results"), h("option", { value: "fail" }, "Failures"), h("option", { value: "pass" }, "Passes"),
          h("option", { value: "error" }, "Errors"), h("option", { value: "cap" }, "Token cap hits")),
        h("select", { id: "ex-config", onchange: (e) => { ex.config = e.target.value; ex.limit = 30; renderExplorer(filtered(MODEL)); } }));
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
      if (ex.result === "error" && !r.error) return false;
      if (ex.result === "cap" && !/token cap/.test(r.reason || "")) return false;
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
      tb.append(h("tr", { class: "clickable", tabindex: "0", title: "Open every answer to this task",
        onclick: () => openTask(r.task_id), onkeydown: (e) => { if (e.key === "Enter") openTask(r.task_id); } },
        tdTask, h("td", null, "L" + r.level), h("td", null, CAT_LABEL[r.category] || r.category),
        h("td", null, cfgLabel(r, true)),
        h("td", { class: r.error ? "bad" : r.pass ? "ok" : "bad" }, r.error ? "error" : r.pass ? "✓" : "✗ " + (r.reason || "")),
        h("td", { class: "ans mono", title: (r.error || r.response || "(empty)").slice(0, 400) }, (r.error || r.response || "(empty)").slice(0, 300)),
        h("td", { class: "num" }, secs(r.seconds)), h("td", { class: "num" }, r.completion_tokens), h("td", { class: "num" }, num(r.tokens_per_second, 1))));
    }
    t.append(tb);
    const more = $("#explorer-more");
    more.innerHTML = "";
    more.append(h("span", { class: "muted" }, `${Math.min(ex.limit, list.length)} of ${list.length} answers `));
    if (list.length > ex.limit) more.append(h("button", { type: "button", onclick: () => { ex.limit += 60; renderExplorer(filtered(MODEL)); } }, "Show more"));
  }

  // ---------------------------------------------------------------- saved runs view
  async function loadRunsMeta() {
    if (STATIC) {
      state.runsMeta = STATIC.runs.map((r) => ({ id: r.id, name: r.name, created: r.created, status: r.status, provider: r.provider,
        models: (r.settings && r.settings.models) || [], levels: (r.settings && r.settings.levels) || [], done: (r.results || []).length,
        total: r.total, passed: (r.results || []).filter((x) => x.pass && !x.error && !x.skipped).length,
        scored: (r.results || []).filter((x) => !x.skipped && !x.error).length, imported: r.imported }));
      for (const r of STATIC.runs) state.loaded.set(r.id, r);
      state.selectedRuns = new Set(STATIC.runs.map((r) => r.id));
      return;
    }
    const res = await api("/api/runs");
    state.runsMeta = res.runs || [];
    const ids = new Set(state.runsMeta.map((r) => r.id));
    for (const id of [...state.selectedRuns]) if (!ids.has(id)) state.selectedRuns.delete(id);
    if (!state.selectedRuns.size && !store.get("selectedTouched", false)) {
      state.runsMeta.filter((r) => r.status !== "running").slice(0, 12).forEach((r) => state.selectedRuns.add(r.id));
    }
  }
  async function ensureLoaded() {
    if (STATIC) return;
    const need = [...state.selectedRuns].filter((id) => !state.loaded.has(id) || state.loaded.get(id).status === "running");
    await Promise.all(need.map(async (id) => { try { state.loaded.set(id, await api("/api/runs/" + id)); } catch (e) { state.selectedRuns.delete(id); } }));
  }
  function renderRuns() {
    const t = $("#runs-table");
    t.innerHTML = "";
    $("#runs-note").textContent = STATIC ? "This report is a snapshot: these are the runs it contains."
      : state.info ? `Runs are saved as JSON in ${state.info.results_dir}. Import accepts this app's files and bench-*.json from the Local AI Workbench.` : "";
    const head = h("tr", null, h("th", null, h("input", { type: "checkbox", "aria-label": "Select all", checked: state.runsMeta.length && state.runsMeta.every((r) => state.selectedRuns.has(r.id)),
      onchange: (e) => { state.runsMeta.forEach((r) => (e.target.checked ? state.selectedRuns.add(r.id) : state.selectedRuns.delete(r.id))); selectionChanged(); renderRuns(); } })),
      ["Name", "Created", "Provider", "Models", "Levels", "Progress", "Pass rate", "Errors", "Status", ""].map((x) => h("th", null, x)));
    const tb = h("tbody");
    if (!state.runsMeta.length) tb.append(h("tr", null, h("td", { colspan: 11, class: "muted" }, "No saved runs yet.")));
    for (const r of state.runsMeta) {
      const created = r.created ? new Date(r.created) : null;
      tb.append(h("tr", null,
        h("td", null, h("input", { type: "checkbox", checked: state.selectedRuns.has(r.id), "aria-label": "Select " + r.name,
          onchange: (e) => { e.target.checked ? state.selectedRuns.add(r.id) : state.selectedRuns.delete(r.id); selectionChanged(); } })),
        h("td", null, h("b", null, r.name || r.id), r.imported ? h("span", { class: "tag" }, "imported") : null),
        h("td", null, created ? created.toLocaleString([], { dateStyle: "medium", timeStyle: "short" }) : ""),
        h("td", null, r.provider),
        h("td", { class: "wrap", style: "max-width:340px" }, (r.models || []).join(", ")),
        h("td", null, levelSpan(r.levels || [])),
        h("td", { class: "num" }, `${r.done}/${r.total || r.done}`),
        h("td", { class: "num" }, r.scored ? pct(r.passed / r.scored) : "–"),
        h("td", { class: "num" + (r.errors ? " bad" : "") }, r.errors || 0),
        h("td", { class: r.status === "failed" ? "bad" : "", title: r.error || "" }, r.status + (r.error ? " ⓘ" : "")),
        h("td", { class: "actions" }, STATIC || !r.resumable || r.status === "running" ? null : h("button", { type: "button",
          title: "Re-send the requests that failed or were never sent; results fill the same run",
          onclick: () => resumeRun(r.id, r.name) }, `Resume (${r.resumable})`),
          STATIC ? null : h("button", { type: "button", class: "danger", disabled: r.status === "running", onclick: async () => {
          if (!confirm(`Delete "${r.name}"? Its results file is removed and this cannot be undone.`)) return;
          try { await api("/api/runs/" + r.id, { method: "DELETE" }); state.selectedRuns.delete(r.id); state.loaded.delete(r.id); await refreshAll(); }
          catch (e) { alert(e.message); }
        } }, "Delete"))));
    }
    t.append(h("thead", null, head), tb);
    $("#report-btn").hidden = !!STATIC;
    $("#import-file").parentElement.hidden = !!STATIC;
  }
  function selectionChanged() {
    store.set("selectedRuns", [...state.selectedRuns]);
    store.set("selectedTouched", true);
    MODEL = null;
  }

  // ---------------------------------------------------------------- new run view
  const runForm = { provider: "ollama", models: [], selected: new Set(), levels: new Set([1]), loading: false };
  async function loadModels() {
    const list = $("#model-list");
    list.innerHTML = '<div class="muted" style="padding:8px">Loading models…</div>';
    try {
      const free = runForm.provider === "openrouter" && $("#or-free").checked ? "&free=1" : "";
      const key = $("#p-key").value.trim(), url = $("#p-url").value.trim();
      const headers = {};
      if (key) headers["X-Api-Key"] = key;
      if (url && runForm.provider !== "ollama" && runForm.provider !== "openrouter") headers["X-Base-Url"] = url;
      const res = await api(`/api/models?provider=${encodeURIComponent(runForm.provider)}${free}`, { headers });
      runForm.models = res.models || [];
      renderModelList();
    } catch (e) {
      list.innerHTML = "";
      list.append(h("div", { class: "form-error", style: "padding:8px" },
        runForm.provider === "ollama" ? `Could not reach Ollama (${e.message}). Is it running?`
          : `Could not load the model list: ${e.message}. ` + (presetOf(runForm.provider).local ? "Is the server running at that address?" : "Check the key; you can also type a model ID below.")));
      runForm.models = [];
      renderManualModels(list);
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
      const meta = [badge, m.size ? (m.size / 1e9).toFixed(1) + " GB" : "", m.context_length ? Math.round(m.context_length / 1000) + "k ctx" : ""].filter(Boolean).join(" · ");
      list.append(h("label", { class: "model-item" },
        h("input", { type: "checkbox", checked: runForm.selected.has(m.id), onchange: (e) => { e.target.checked ? runForm.selected.add(m.id) : runForm.selected.delete(m.id); updateEstimate(); } }),
        h("span", { class: "mid", title: m.id }, m.id), h("span", { class: "muted small" }, meta)));
    }
    updateEstimate();
  }
  function renderLevelChips() {
    const box = $("#level-chips");
    box.innerHTML = "";
    for (const l of LEVELS) box.append(h("button", { type: "button", class: "chip", "aria-pressed": runForm.levels.has(l) ? "true" : "false",
      onclick: () => { runForm.levels.has(l) ? runForm.levels.delete(l) : runForm.levels.add(l); renderLevelChips(); updateEstimate(); } }, "L" + l));
  }
  function formSettings() {
    return {
      models: [...runForm.selected],
      levels: [...runForm.levels].sort((a, b) => a - b),
      modes: $$('input[name="mode"]:checked').map((i) => i.value),
      variants: $$('input[name="variant"]:checked').map((i) => i.value),
      runs: Number($("#f-runs").value) || 1,
      temperature: Number($("#f-temp").value) || 0,
      max_tokens: Number($("#f-max").value) || 2048,
      timeout_seconds: Number($("#f-timeout").value) || 300,
      seed: 42,
    };
  }
  function updateEstimate() {
    const s = formSettings();
    const tasksPerLevel = 10;
    const n = s.models.length * s.modes.length * s.variants.length * s.levels.length * tasksPerLevel * s.runs;
    $("#model-count").textContent = runForm.selected.size ? `${runForm.selected.size} selected` : "";
    const box = $("#estimate");
    box.innerHTML = "";
    if (!n) { box.textContent = "Choose at least one model, level, thinking mode and prompt."; return; }
    box.append(h("div", null, h("b", null, n.toLocaleString()), ` requests (${s.models.length} model${s.models.length > 1 ? "s" : ""} × ${s.modes.length} thinking × ${s.variants.length} prompt × ${s.levels.length * tasksPerLevel} tasks × ${s.runs} run${s.runs > 1 ? "s" : ""}).`));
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
      box.append(h("div", null, "Thinking runs can take minutes per answer on a laptop; raise max tokens to 2048+ so answers are not cut off."));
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
  function selectProvider(name) {
    runForm.provider = name; runForm.selected.clear(); runForm.manual = [];
    const p = presetOf(name);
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
  }
  function renderManualModels(list) {
    for (const id of runForm.manual || []) {
      list.append(h("label", { class: "model-item" },
        h("input", { type: "checkbox", checked: runForm.selected.has(id), onchange: (e) => { e.target.checked ? runForm.selected.add(id) : runForm.selected.delete(id); updateEstimate(); } }),
        h("span", { class: "mid", title: id }, id), h("span", { class: "custom-tag" }, "added by you")));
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
      if (!seen) state.feed = [];
      state.lastFinished = null;
      state.loaded.delete(id);
      go("run");
      await refreshMeta();
    } catch (e) { alert(e.message); }
  }

  async function startRun(e) {
    e.preventDefault();
    const err = $("#form-error");
    err.textContent = "";
    const settings = formSettings();
    const body = Object.assign({ provider: runForm.provider, name: $("#f-name").value.trim(), settings }, providerOptions(runForm.provider));
    $("#start-btn").disabled = true;
    try {
      state.lastFinished = null;
      state.active = { id: "", name: body.name || "Starting…", done: 0, total: 0 };
      renderProgress();
      const meta = await api("/api/runs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
      // progress events may already have arrived for this run: keep them
      const seen = state.active && state.active.id === meta.id; // progress events may have come first
      state.active = Object.assign({}, meta, seen ? { done: state.active.done } : {});
      if (!seen) state.feed = [];
      renderProgress();
      await refreshMeta();
    } catch (ex) {
      err.textContent = ex.message;
      if (state.active && !state.active.id) { state.active = null; renderProgress(); }
    } finally {
      $("#start-btn").disabled = false;
    }
  }
  function renderProgress() {
    const box = $("#progress-body");
    const a = state.active;
    const pill = $("#live-pill");
    if (!a) {
      pill.hidden = true;
      if (!state.lastFinished) { box.className = "muted"; box.textContent = "No run in progress."; return; }
    }
    const cur = a || state.lastFinished;
    box.className = "";
    box.innerHTML = "";
    const done = cur.done || 0, total = cur.total || 0;
    const feed = state.feed || [];
    const att = feed.filter((r) => !r.skipped && !r.error);
    const errs = feed.filter((r) => !r.skipped && r.error);
    const passed = att.filter((r) => r.pass).length;
    const busy = errs.some((r) => /rate-limited|^not run/.test(r.error));
    if (a) { pill.hidden = false; pill.textContent = `Running ${done}/${total}`; }
    box.append(
      h("div", null, h("b", null, cur.name || cur.id), " ", h("span", { class: "muted" }, a ? (cur.resuming ? "resuming" : "running") : cur.status)),
      h("div", { class: "progress-track" }, h("div", { class: "progress-fill", style: `width:${total ? (done / total) * 100 : 0}%` })),
      h("div", { class: "muted" }, `${done} of ${total} requests · ${att.length ? pct(passed / att.length) : "–"} of answers passed` +
        (errs.length ? ` · ${errs.length} error${errs.length > 1 ? "s" : ""} (not scored)` : "") + (cur.error ? ` · ${cur.error}` : "")),
      busy ? h("div", { class: "note small", style: "margin-top:10px" }, BUSY_HINT) : "",
      h("div", { class: "actions", style: "margin-top:10px" },
        a ? h("button", { type: "button", class: "danger", onclick: async () => { try { await api(`/api/runs/${a.id}/cancel`, { method: "POST" }); } catch (e) { alert(e.message); } } }, "Stop run (keeps results)") : null,
        !a && cur.resumable > 0 ? h("button", { type: "button", class: "primary", onclick: () => resumeRun(cur.id, cur.name) },
          `Resume: re-send ${cur.resumable} request${cur.resumable > 1 ? "s" : ""}`) : null,
        h("button", { type: "button", onclick: async () => {
          state.selectedRuns.add(cur.id || cur.run_id); selectionChanged(); state.loaded.delete(cur.id || cur.run_id); await refreshAll(); go("dashboard");
        } }, "Open in dashboard")));
    const list = h("div", { class: "feed" });
    for (const r of feed.slice(-200).reverse()) {
      list.append(h("div", { class: "feed-row" },
        h("span", { class: r.skipped ? "muted" : r.error ? "bad" : r.pass ? "ok" : "bad" },
          r.skipped ? "skip" : r.error ? (/^not run/.test(r.error) ? "not sent" : "error") : r.pass ? "pass" : "fail"),
        h("span", { class: "resp", title: r.error || r.response }, `${r.model} · ${r.mode} · ${r.variant} · ${r.task_id} — ${r.skipped ? r.error : (r.error || r.response || "(empty)")}`),
        h("span", { class: "num muted" }, secs(r.seconds)), h("span", { class: "num muted" }, (r.completion_tokens || 0) + " tok")));
    }
    box.append(list);
  }
  function connectEvents() {
    if (STATIC || !window.EventSource) return;
    const es = new EventSource("/api/events");
    es.onmessage = (m) => {
      let ev;
      try { ev = JSON.parse(m.data); } catch (e) { return; }
      if (ev.type === "progress") {
        if (!state.active || state.active.id !== ev.run_id) { state.active = { id: ev.run_id, name: "", done: 0, total: ev.total }; state.feed = []; }
        state.active.done = ev.done; state.active.total = ev.total;
        (state.feed = state.feed || []).push(ev.result);
        if (state.feed.length > 2000) state.feed.splice(0, 500);
        if (state.view === "run") renderProgress(); else $("#live-pill").hidden = false, $("#live-pill").textContent = `Running ${ev.done}/${ev.total}`;
      } else if (ev.type === "status") {
        state.lastFinished = Object.assign({}, state.active || {}, { id: ev.run_id, status: ev.status, error: ev.error, done: ev.done, total: ev.total,
          errors: ev.errors || 0, resumable: ev.resumable || 0 });
        state.active = null;
        state.loaded.delete(ev.run_id);
        renderProgress();
        refreshAll();
      }
    };
  }

  // ---------------------------------------------------------------- routing & boot
  function go(view) {
    if (STATIC && view !== "dashboard" && view !== "runs") view = "dashboard";
    state.view = view;
    for (const t of $$(".tab")) t.setAttribute("aria-selected", t.dataset.view === view ? "true" : "false");
    for (const v of $$(".view")) v.hidden = v.id !== "view-" + view;
    if (view === "dashboard") renderDashboard();
    if (view === "runs") renderRuns();
    if (view === "run") {
      renderProgress();
      if (!runForm.started) {
        runForm.started = true;
        const saved = store.get("provider", "ollama");
        selectProvider(((state.info && state.info.providers) || []).some((p) => p.name === saved) ? saved : "ollama");
      }
    }
    if (!STATIC) { try { history.replaceState(null, "", "#" + view); } catch (e) { /* file URL */ } }
  }
  async function refreshMeta() { await loadRunsMeta(); if (state.view === "runs") renderRuns(); }
  async function refreshAll() {
    await loadRunsMeta();
    await ensureLoaded();
    MODEL = null;
    if (state.view === "dashboard") renderDashboard();
    if (state.view === "runs") renderRuns();
  }



  async function boot() {
    // colour scheme (the head script already applied the saved one); an old light/dark choice carries over
    { const old = store.get("theme", null), cur = scheme();
      if (old && !store.get("scheme", null)) setScheme(cur.palette, old); else document.documentElement.dataset.themeResolved = cur.mode; }
    const pop = $("#theme-pop"), tbtn = $("#theme-btn");
    const closePop = () => { pop.hidden = true; tbtn.setAttribute("aria-expanded", "false"); };
    tbtn.onclick = (e) => { e.stopPropagation(); if (pop.hidden) { renderThemePop(); pop.hidden = false; tbtn.setAttribute("aria-expanded", "true"); } else closePop(); };
    document.addEventListener("click", (e) => { if (!pop.hidden && !e.composedPath().includes(pop)) closePop(); });
    // dashboard sections and the filters panel
    $("#dash-sections").addEventListener("click", (e) => { const b = e.target.closest("[data-sec]"); if (b) showSection(b.dataset.sec); });
    $("#dash-sections").addEventListener("keydown", (e) => {
      if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
      const i = SECTIONS.indexOf(state.section);
      showSection(SECTIONS[(i + (e.key === "ArrowRight" ? 1 : SECTIONS.length - 1)) % SECTIONS.length], true);
    });
    showSection(state.section);
    $("#filters-btn").onclick = () => { const f = $("#filters"), open = f.hidden; f.hidden = !open; $("#filters-btn").setAttribute("aria-expanded", open ? "true" : "false"); };
    // a click outside the side panel closes it (clicks that open it come from the matrix or the responses table)
    document.addEventListener("click", (e) => {
      const det = $("#task-detail");
      const path = e.composedPath();
      if (det.hidden || path.includes(det) || path.some((el) => el.id === "task-matrix" || el.id === "explorer")) return;
      closeTask();
    });
    document.addEventListener("keydown", (e) => {
      if (e.key !== "Escape") return;
      if (!pop.hidden) { closePop(); tbtn.focus(); }
      else if (!$("#task-detail").hidden) closeTask();
      else if (!$("#filters").hidden) { $("#filters").hidden = true; $("#filters-btn").setAttribute("aria-expanded", "false"); $("#filters-btn").focus(); }
    });
    for (const t of $$(".tab")) t.onclick = () => go(t.dataset.view);
    $("#live-pill").onclick = () => go("run");

    if (STATIC) {
      $$('.tab[data-view="run"]').forEach((t) => (t.hidden = true));
      const gen = STATIC.generated ? new Date(STATIC.generated).toLocaleString() : "";
      const note = $("#static-note");
      note.hidden = false;
      note.textContent = `Standalone report generated ${gen} by llm-bench · ${STATIC.runs.length} run${STATIC.runs.length === 1 ? "" : "s"}. All charts are interactive; nothing is sent anywhere.`;
    } else {
      try { state.info = await api("/api/info"); } catch (e) { /* server not reachable */ }
      if (state.info && state.info.active) {
        const a = state.info.active;
        state.active = { id: a.id, name: a.name, done: (a.results || []).length, total: a.total };
        state.feed = (a.results || []).slice(-200);
      }
      // run form wiring
      const sel = $("#provider-select");
      const provs = (state.info && state.info.providers) || [{ name: "ollama", label: "Ollama (local)", local: true }];
      const local = h("optgroup", { label: "On this computer" }), cloud = h("optgroup", { label: "Cloud (free tiers)" });
      for (const p of provs) (p.local ? local : cloud).append(h("option", { value: p.name }, p.label + (p.key_set ? " ✓" : "")));
      sel.append(local, cloud);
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
        const [a, z] = b.dataset.levels.split("-").map(Number);
        runForm.levels = new Set(LEVELS.filter((l) => l >= a && l <= (z || a)));
        renderLevelChips(); updateEstimate();
      };
      $("#run-form").addEventListener("input", updateEstimate);
      $("#run-form").addEventListener("submit", startRun);
      renderLevelChips();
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
        if (ok) { selectionChanged(); await refreshAll(); }
      };
      $("#report-btn").onclick = () => {
        const ids = [...state.selectedRuns];
        if (!ids.length) { alert("Tick at least one run."); return; }
        location.href = "/api/report?ids=" + ids.join(",");
      };
      connectEvents();
    }
    $("#open-btn").onclick = async () => { selectionChanged(); await ensureLoaded(); MODEL = null; go("dashboard"); };

    await loadRunsMeta();
    await ensureLoaded();
    const start = (location.hash || "").slice(1);
    go(["dashboard", "run", "runs"].includes(start) ? start : (state.runsMeta.length ? "dashboard" : (STATIC ? "dashboard" : "run")));
  }

  // test hook for automated checks
  window.__bench = { state, buildModel: () => buildModel(), stats, configsOf };
  boot().catch((e) => {
    console.error(e);
    const empty = $("#dash-empty");
    empty.hidden = false; empty.textContent = "Could not start the dashboard: " + e.message;
  });
})();
