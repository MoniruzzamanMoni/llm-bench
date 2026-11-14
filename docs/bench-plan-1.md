# Bench plan 1: 7–9B open-weight models at 4-bit

**Question:** on this machine (Apple M4, 16 GB RAM), how much does stepping up from today's 3–4B models to a
7–9B model buy, which family is best per task type, and is the 12B gemma4 worth its 3× slower answers?

Model data was checked on ollama.com on 2026-11-14. Sizes are the download sizes of the default tag. Run `ollama list`
after pulling to confirm them.

---

## 1. Candidates (not installed yet)

All default tags are 4-bit: `Q4_K_M`, or `Q4_0` for gemma2.

| Family | Tag | Params | Quant | Download | Thinking | Other | Released | Why include it |
|---|---|---|---|---|---|---|---|---|
| Qwen | `qwen3.5:9b` | 8.95B (+0.46B vision) | Q4_K_M | 6.6 GB (a 7.6 GB manifest is also listed) | yes | vision, tools | 2026 | newest Qwen; compare with your qwen3.5:4b |
| Qwen | `qwen3:8b` | 8.19B | Q4_K_M | 5.2 GB | yes | tools | 2025 | strong reasoning generation, smaller download |
| Qwen | `qwen2.5:7b` | 7.62B | Q4_K_M | 4.7 GB | no | tools | 2024 | older baseline: how much did 2024 → 2026 improve? |
| Qwen | `qwen3-vl:8b` *(optional)* | 8.19B (+0.58B vision) | Q4_K_M | 6.2 GB | yes | vision, tools | 2025 | for future image tasks; text-only scores still count |
| Llama | `llama3.1:8b` | 8.03B | Q4_K_M | 4.9 GB | no | tools, 128K context | 2024 | the only 7–9B Llama (llama3.2 is 1–3B, llama4 is large MoE) |
| Mistral | `ministral-3:8b` | 8.92B | Q4_K_M | 6.0 GB | no | vision, tools, 256K context | 2025 | compare with your ministral-3:3b |
| Mistral | `mistral:7b` | 7.25B | Q4_K_M | 4.4 GB | no | tools | 2024 (v0.3) | older baseline |
| Gemma | `gemma2:9b` | 9.24B | Q4_0 | 5.4 GB | no | – | 2024 | the **only** 7–9B Gemma (see note) |

**Gemma note:** gemma3 goes from 4b straight to 12b, and gemma4 from e4b to 12b. You already have gemma4:e4b and
gemma4:12b, so gemma2:9b only tells you how an older generation compares, not what is best today.

**Thinking:** only the Qwen 3, 3.5 and 3-vl models can switch thinking on and off. For every other model the app
records thinking "on" as *unsupported* and skips it, so the thinking phase includes only those three.

**Optional extra outside the four families:** `granite4:7b-a1b-h` (4.2 GB, Q4_K_M) is a 7B mixture-of-experts with
about 1B active parameters, so it should be very fast. It is worth a look next to your granite4.2:3b.

**Baselines (already installed, already measured on the Default profile):**

| Model | Size | Pass rate, levels 1–10, model default | Avg time |
|---|---|---|---|
| gemma4:12b | 8.0 GB | 97% | 34.7 s |
| gemma4:e4b | 6.6 GB | 91% | 8.7 s |
| granite4.2:3b | 2.2 GB | 89% | 15 s |
| qwen3.5:4b | 3.3 GB | 86% | 37 s |

---

## 2. Disk space: pull in waves

**Free space: 12 GB** (of 228 GB). Ollama already stores 45 GB of models. The 7 required candidates total about
**37–38 GB**, or about 43–44 GB with qwen3-vl, so they don't fit at once.

**Option A: waves (no deletions of your models).** Pull about 10 GB, run every phase for those models, then remove
them. Run files keep all the answers and metrics, so removing a model loses nothing.

| Wave | Models | Download |
|---|---|---|
| 1 | qwen3:8b + llama3.1:8b | 10.1 GB |
| 2 | ministral-3:8b + mistral:7b | 10.4 GB |
| 3 | qwen3.5:9b | 6.6–7.6 GB |
| 4 | qwen2.5:7b + gemma2:9b | 10.1 GB |
| 5 *(optional)* | qwen3-vl:8b (+ granite4:7b-a1b-h) | 6.2 GB (10.4 GB) |

**Option B: free about 8 GB first.** These installed models are old or unlikely to matter for your presentation:
`llama2-uncensored` (3.8 GB, 2023), `deepscaler` (3.6 GB, a math-only fine-tune), `tinyllama` (0.6 GB). Removing them
gives about 20 GB free, so you could pull 3 models per wave. This is your call; nothing is removed by this plan.

```bash
df -h ~                 # check free space before every wave
ollama list             # confirm real sizes after pulling
```

---

## 3. Before the first wave

1. **Import the presentation profiles**, so every wave also measures real tasks, not only the generic Default set.
   In the dashboard: **Tasks → New profile… → Import tasks from a file**. Use the bundles in `examples/profiles/` and
   these ids (the commands below use them):

   | File | Profile id |
   |---|---|
   | `examples/profiles/invoice-extraction.json` | `invoices` |
   | `examples/profiles/support-triage.json` | `support` |
   | `examples/profiles/policy-qa.json` | `policy` |

2. **Re-run the baselines with thinking off on every level.** Your existing "off" runs skipped levels 2–5, and phase 1
   below needs a like-for-like comparison:

   ```bash
   ./llm-bench run -provider ollama -models "granite4.2:3b,gemma4:e4b,gemma4:12b,qwen3.5:4b" \
     -profile default,invoices,support,policy -level all -think off -prompts plain \
     -name "bench-plan-1 · baselines · thinking off"
   ```

3. Close heavy apps. An 8B model at 4-bit needs about 5–8 GB of RAM once its context is loaded, and the app loads one
   model at a time.

---

## 4. Each wave

Replace `MODELS` with the wave's models, e.g. `qwen3:8b,llama3.1:8b`. **Thinking models** in a wave are the Qwen 3,
3.5 and 3-vl ones.

```bash
ollama pull qwen3:8b && ollama pull llama3.1:8b          # wave 1 example

# Phase 0: smoke test (a few minutes). Does the model run and follow the reply format?
./llm-bench run -provider ollama -models "MODELS" -level 1 -think off -name "bench-plan-1 · wave N · smoke"

# Phase 1: the main comparison. Every task, thinking off, plain prompt.
./llm-bench run -provider ollama -models "MODELS" -profile default,invoices,support,policy \
  -level all -think off -prompts plain -name "bench-plan-1 · wave N · main"

# Phase 2: thinking on, thinking models only, hard levels and the real profiles.
./llm-bench run -provider ollama -models "THINKING_MODELS" -profile default,invoices,support,policy \
  -level all -think on -prompts plain -name "bench-plan-1 · wave N · thinking"

# Phase 3: does a worked example help? Thinking off.
./llm-bench run -provider ollama -models "MODELS" -profile default \
  -level 6-10 -think off -prompts example -name "bench-plan-1 · wave N · example"

# After checking the dashboard:
ollama rm qwen3:8b llama3.1:8b
```

A run can be stopped with Ctrl+C and continued later with `./llm-bench resume <run-id>`.

### Rough time per model (estimates, not measurements)

Based on measured speeds on this machine (gemma4:12b about 8 tok/s, gemma4:e4b about 15 tok/s, granite4.2:3b about
27 tok/s). An 8B model at 4-bit should land around 12–20 tok/s.

| Phase | Requests per model | Thinking off | Thinking on |
|---|---|---|---|
| 0 smoke | 10 | about 1 min | – |
| 1 main | Default 100 + profiles about 75 | about 5–10 min | – |
| 2 thinking | about 175 | – | about 1.5–3 h |
| 3 example | 50 | about 2–4 min | – |

A wave without thinking models takes about 30 minutes; with one thinking model, plan an evening (or run phase 2
overnight).

---

## 5. What to look at after each wave

In the dashboard, select the wave's runs plus the baselines. Use the **Profile** filter to view one task set at a
time.

| Question | Where | Write down |
|---|---|---|
| Is 7–9B clearly better than 3–4B? | Leaderboard with **Common tasks only** on; look at the confidence ranges | pass rate and range per model |
| Which family wins which kind of task? | Category strength map, per profile | best family per category |
| Does thinking pay for itself? | "What thinking and examples change" | points gained vs time multiplier |
| Smallest model that is good enough? | Recommendation card: model size ≤ 6 GB, ≤ 5 s per answer, ≥ 90% pass | the recommended model per profile |
| Did older models (2024) lose by much? | qwen2.5 vs qwen3 vs qwen3.5; mistral:7b vs ministral-3:8b | generation gain in points |
| Where do all models fail? | Task matrix: columns that are red for everyone | task ids to fix or keep as "hard" |

### Results sheet

| Model | Size | Default L1–10 (off) | Invoices | Support | Policy | Thinking gain | Avg s (off) | Notes |
|---|---|---|---|---|---|---|---|---|
| qwen3.5:9b | | | | | | | | |
| qwen3:8b | | | | | | | | |
| qwen2.5:7b | | | | | | – | | |
| llama3.1:8b | | | | | | – | | |
| ministral-3:8b | | | | | | – | | |
| mistral:7b | | | | | | – | | |
| gemma2:9b | | | | | | – | | |
| qwen3-vl:8b | | | | | | | | |
| *baselines* granite4.2:3b, gemma4:e4b, gemma4:12b, qwen3.5:4b | | | | | | | | |

---

## 6. Expected outcome

By the end you have three things you can show:

1. **One chart:** pass rate against model size for 12 local models on the same tasks, with ranges.
2. **A recommendation per real task**, e.g. "invoice extraction: model X, Y GB, Z% at T seconds".
3. **A generation story:** what two years of open-weight progress bought at the same 7–9B size.
