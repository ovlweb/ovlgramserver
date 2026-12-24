import { useState } from "react";
import { api, errorMessage } from "../api";
import type { EnvGroup } from "../types";
import { Alert, SectionHead } from "./ui";

const providers = [
  { id: "openai", label: "OpenAI", kind: "openai_responses", prefix: "OPENAI", baseURL: "https://api.openai.com/v1" },
  { id: "gemini", label: "Google Gemini", kind: "gemini", prefix: "GEMINI", baseURL: "https://generativelanguage.googleapis.com/v1beta" },
  { id: "anthropic", label: "Anthropic", kind: "anthropic", prefix: "ANTHROPIC", baseURL: "https://api.anthropic.com/v1" },
  { id: "kimi", label: "Kimi / Moonshot", kind: "openai_chat", prefix: "KIMI", baseURL: "https://api.moonshot.cn/v1" },
  { id: "openai-compatible", label: "OpenAI-compatible endpoint", kind: "openai_chat", prefix: "OPENAI_COMPATIBLE", baseURL: "" }
];

export function AIProviderSettings({ group, onSaved }: { group: EnvGroup; onSaved: () => void }) {
  const fields = Object.fromEntries(group.fields.map((field) => [field.key, field]));
  const chain = fields.TELESRV_AI_PROVIDERS?.value ?? "local";
  const [providerID, setProviderID] = useState(chain.split(",").map((name) => name.trim()).find((name) => providers.some((provider) => provider.id === name)) ?? "");
  const provider = providers.find(({ id }) => id === providerID);

  return (
    <section className="section-block settings-panel">
      <SectionHead title="AI provider" text={`Current provider chain: ${chain || "local"}`} />
      <div className="gift-fields-grid">
        <label>
          <span>Provider</span>
          <select value={providerID} onChange={(event) => setProviderID(event.target.value)}>
            <option value="">Select a provider</option>
            {providers.map(({ id, label }) => <option key={id} value={id}>{label}</option>)}
          </select>
        </label>
      </div>
      {provider && <ProviderForm key={provider.id} provider={provider} fields={fields} onSaved={onSaved} />}
    </section>
  );
}

function ProviderForm({ provider, fields, onSaved }: {
  provider: typeof providers[number];
  fields: Record<string, EnvGroup["fields"][number]>;
  onSaved: () => void;
}) {
  const prefix = `TELESRV_AI_${provider.prefix}_`;
  const [model, setModel] = useState(fields[prefix + "MODEL"]?.value ?? "");
  const [baseURL, setBaseURL] = useState(fields[prefix + "BASE_URL"]?.value || fields[prefix + "BASE_URL"]?.default_value || provider.baseURL);
  const [apiKey, setAPIKey] = useState("");
  const [business, setBusiness] = useState(["ai", "compose_ai", "ai_compose", "aicompose", "kimi"].includes(fields.TELESRV_BUSINESS_AI_PROVIDER?.value ?? ""));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const hasKey = fields[prefix + "API_KEY"]?.configured === true;

  async function save(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setSaved(false);
    if (!apiKey.trim() && !hasKey) {
      setError("Enter the provider’s API key.");
      return;
    }
    if (baseURL.trim()) {
      try {
        const endpoint = new URL(baseURL.trim());
        if (!["https:", "http:"].includes(endpoint.protocol) || endpoint.username || endpoint.password || endpoint.search || endpoint.hash) {
          throw new Error("Invalid endpoint");
        }
      } catch {
        setError("Enter an HTTP or HTTPS base URL without credentials, query parameters or a fragment.");
        return;
      }
    }
    const fallback = (fields.TELESRV_AI_PROVIDERS?.value ?? "").split(",").map((name) => name.trim()).filter((name) => name && name !== provider.id && name !== "local");
    const chain = [provider.id, ...new Set(fallback), "local"].join(",");
    const existingBusinessMode = fields.TELESRV_BUSINESS_AI_PROVIDER?.value;
    const endpoint = baseURL.trim() || provider.baseURL;
    const values: Record<string, string> = {
      TELESRV_AI_ENABLED: "true",
      TELESRV_AI_PROVIDERS: chain,
      TELESRV_BUSINESS_AI_PROVIDER: business ? "ai" : (existingBusinessMode === "echo" ? "echo" : "template"),
      [prefix + "KIND"]: provider.kind,
      [prefix + "MODEL"]: model.trim(),
      [prefix + "BASE_URL"]: endpoint
    };
    if (apiKey.trim()) values[prefix + "API_KEY"] = apiKey.trim();
    setBusy(true);
    try {
      const result = await api.action("/api/actions/update-server-env", { values, confirm: true, reason: "Configure AI provider" });
      if (result.status !== "completed") throw new Error(result.error || result.message);
      setAPIKey("");
      setSaved(true);
      onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={save}>
      <div className="gift-fields-grid">
        <label><span>API key</span><input type="password" autoComplete="new-password" value={apiKey} placeholder={hasKey ? "Saved key" : undefined} onChange={(event) => setAPIKey(event.target.value)} /></label>
        <label><span>Model</span><input value={model} required={provider.id === "openai-compatible" || provider.id === "kimi"} placeholder="Provider default" onChange={(event) => setModel(event.target.value)} /></label>
        <label><span>Base URL</span><input type="url" required={!provider.baseURL} placeholder={provider.baseURL || "https://your-provider.example/v1"} value={baseURL} onChange={(event) => setBaseURL(event.target.value)} /></label>
      </div>
      <label className="check-row">
        <input type="checkbox" checked={business} onChange={(event) => setBusiness(event.target.checked)} />
        Use this provider for Business auto-replies
      </label>
      <div className="settings-save-row">
        {saved && <span className="settings-save-note" role="status">Provider saved. Restart the server to apply changes.</span>}
        <button className="btn primary" type="submit" disabled={busy}>{busy ? "Saving…" : "Save provider"}</button>
      </div>
      {error && <Alert>{error}</Alert>}
    </form>
  );
}
