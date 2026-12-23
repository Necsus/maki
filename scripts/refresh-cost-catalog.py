#!/usr/bin/env python3
"""Generate Maki's embedded API equivalents from a public models.dev snapshot."""

import argparse
import datetime
import json
from pathlib import Path
from urllib.request import urlopen

SOURCE = "https://models.dev/experimental/v2.0/api.json?include=openai-chatgpt&type=chat"
DEST = Path(__file__).resolve().parents[1] / "internal/pricing/catalog.json"


def equivalents(catalog):
    models = {route: provider["models"] for route, provider in catalog.items()}

    def equivalent(provider, model):
        entry = models[provider].get(model, {})
        cost = entry.get("cost", {})
        text = cost.get("text", {})
        prices = [text.get(category, {}).get("price") for category in ("input", "output")]
        if not all(type(p) in (int, float) and p >= 0 for p in prices) or not any(prices):
            return None
        relevant = {"text": {k: text[k] for k in ("input", "output")}}
        text_factors = []
        for multiplier in cost.get("multipliers", []):
            factor = multiplier["factor"]
            if isinstance(factor, dict):
                if "text" not in factor:
                    continue
                factor = {"text": factor["text"]}
            text_factors.append({"when": multiplier["when"], "factor": factor})
        if text_factors:
            relevant["multipliers"] = text_factors
        return {"reference": f"{provider}/{model}", "cost": relevant}

    def canonical(entry):
        provider, _, model = entry.get("canonical_id", "").partition("/")
        return provider, model

    # The same OpenAI model ID is an API equivalent even if the ChatGPT list omits it.
    chatgpt = {model: equivalent("openai", model) for model in models["openai"]}
    for model, entry in models["openai-chatgpt"].items():
        provider, api_model = canonical(entry)
        chatgpt[model] = equivalent(provider, api_model) if provider == "openai" else None

    copilot = {}
    for model, entry in models["github-copilot"].items():
        provider, api_model = canonical(entry)
        if provider in models and provider not in ("github-copilot", "openai-chatgpt", "opencode-go"):
            copilot[model] = equivalent(provider, api_model)

    go = {}
    for model, entry in models["opencode-go"].items():
        # Never use the plan's own cost metadata as an API equivalent.
        paid = models["opencode"].get(model)
        if paid and entry.get("canonical_id") and canonical(paid) == canonical(entry):
            go[model] = equivalent("opencode", model)

    return {route: {k: v for k, v in entries.items() if v is not None}
            for route, entries in {"openai": chatgpt, "copilot": copilot, "opencode-go": go}.items()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, help="use a saved API response instead of downloading it")
    parser.add_argument("--date", type=datetime.date.fromisoformat,
                        default=datetime.datetime.now(datetime.timezone.utc).date(), help="snapshot date (UTC)")
    args = parser.parse_args()
    if args.input:
        data = json.loads(args.input.read_bytes())
    else:
        with urlopen(SOURCE, timeout=30) as response:
            limit = 24 << 20
            raw = response.read(limit + 1)
            if len(raw) > limit:
                raise ValueError("models.dev: catalog exceeds 24 MiB")
            data = json.loads(raw)
    routes = equivalents(data)
    if not all(routes.values()):
        raise ValueError("models.dev: an API equivalent catalog is empty")
    # One row per model keeps tariff updates easy to review.
    out = ["{", f'  "date": "{args.date}",', '  "routes": {']
    for i, (route, entries) in enumerate(routes.items()):
        out.append(f'    "{route}": {{')
        for j, (model, entry) in enumerate(sorted(entries.items())):
            comma = "," if j < len(entries) - 1 else ""
            out.append(f"      {json.dumps(model)}: {json.dumps(entry, separators=(',', ':'), sort_keys=True)}{comma}")
        out.append("    }," if i < len(routes) - 1 else "    }")
    out += ["  }", "}"]
    DEST.write_text("\n".join(out) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
