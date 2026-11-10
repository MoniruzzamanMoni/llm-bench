# Example results

Five runs converted from the markdown reports of the Local AI Workbench benchmark (2026-11-08/09):
level 1 with thinking off/on, and levels 6–10 with thinking off/on × plain/example prompts, for
gemma4:12b, gemma4:e4b, gemma3:4b, llama3.2:3b, granite4.2:3b and qwen3.5:4b on Ollama.

Converted from the reports, not re-run, so a few fields are approximate: the time is the report's
wall time, and where Ollama had reported an impossible generation time the tokens/s was recomputed
from wall time (marked `"tps_source": "wall"`). The level 1 run predates the stricter hello-5 check,
so its pass/fail values are the ones recorded then.

    ./llm-bench serve -results examples/results
