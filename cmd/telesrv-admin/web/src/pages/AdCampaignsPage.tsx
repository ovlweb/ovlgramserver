import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import { ActionButton } from "../components/ActionButton";
import { AdCampaigns } from "../components/AdCampaigns";
import { Alert, LoadingSurface, PageFrame } from "../components/ui";

const key = "TELESRV_AD_CAMPAIGNS";

export function AdCampaignsPage() {
  const [saved, setSaved] = useState<string>();
  const [draft, setDraft] = useState("");
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try {
      const groups = await api.serverEnv();
      const field = groups.flatMap(group => group.fields).find(field => field.key === key);
      if (!field) throw new Error("Campaign configuration is unavailable.");
      setSaved(field.value);
      setDraft(field.value);
      setError("");
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);
  useEffect(() => { void load(); }, [load]);

  const invalid = (() => {
    try {
      const rows = JSON.parse(draft || "[]");
      return rows.findIndex((a: {title:string;text:string;url:string;mediaChannel?:number;mediaPost?:number}) => {
        try { const url = new URL(a.url);
          return !a.title.trim() || !a.text.trim() || url.protocol !== "https:" || !!url.username || !!url.password || !!a.mediaChannel !== !!a.mediaPost;
        } catch { return true; }
      });
    } catch { return 0; }
  })();
  return (
    <PageFrame title="Ad campaigns">
      {error && <Alert>{error}</Alert>}
      {saved === undefined && !error && <LoadingSurface label="Loading campaigns…" />}
      {saved !== undefined && (
        <section className="section-block settings-panel">
          <AdCampaigns value={draft} onChange={setDraft} />
          {invalid >= 0 && <Alert>Campaign {invalid + 1} needs a title, message and HTTPS destination. Provide both media IDs or leave both blank.</Alert>}
          <div className="settings-save-row">
            <span className="settings-save-note">Changes apply on the next ad request. Leave the target blank for all eligible chats.</span>
            {draft !== saved && <button className="btn" type="button" onClick={() => setDraft(saved)}>Discard</button>}
            <ActionButton label="Save campaigns" path="/api/actions/update-server-env" tone="warn"
              payload={() => ({ values: { [key]: draft } })} disabled={draft === saved || invalid >= 0} onDone={load} />
          </div>
        </section>
      )}
    </PageFrame>
  );
}
