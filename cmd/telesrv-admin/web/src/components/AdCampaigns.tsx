import "./AdCampaigns.css";

type Campaign = {
  title: string;
  text: string;
  url: string;
  placement: "channel" | "video" | "bot";
  button?: string;
  target?: number;
  mediaChannel?: number;
  mediaPost?: number;
  paused?: boolean;
  recommended?: boolean;
};

export function AdCampaigns({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  let ads: Campaign[];
  try {
    ads = JSON.parse(value || "[]");
    if (!Array.isArray(ads) || ads.some(ad => !ad || typeof ad !== "object")) throw Error();
  } catch {
    return <label>Repair campaign JSON<textarea value={value} onChange={e => onChange(e.target.value)} /></label>;
  }
  const save = (next: Campaign[]) => onChange(JSON.stringify(next));
  const patch = (index: number, changes: Partial<Campaign>) =>
    save(ads.map((ad, i) => i === index ? { ...ad, ...changes } : ad));

  return <div className="ad-campaigns">
    <div className="settings-save-row">
      <strong>Ad campaigns ({ads.length})</strong>
      <button type="button" className="btn" disabled={ads.length >= 100}
        onClick={() => save([...ads, { title: "", text: "", url: "", placement: "bot" }])}>Add campaign</button>
    </div>
    {ads.map((ad, i) => <details key={i} open>
      <summary><strong>{ad.title || "New campaign"}</strong> <small>{({bot:"Bot chats",channel:"Channel posts",video:"Channel videos"})[ad.placement]}</small> <span className="campaign-status" data-state={!ad.title.trim() || !ad.text.trim() || !ad.url.startsWith("https://") ? "draft" : ad.paused ? "paused" : "live"}>{!ad.title.trim() || !ad.text.trim() || !ad.url.startsWith("https://") ? "Incomplete" : ad.paused ? "Paused" : "Enabled"}</span></summary>
      <div className="ad-fields">
        <label>Placement<select value={ad.placement} onChange={e => patch(i, { placement: e.target.value as Campaign["placement"], target: undefined })}>
          <option value="channel">Channel posts</option><option value="video">Channel videos</option><option value="bot">Bot chats</option>
        </select></label>
        <label>{ad.placement === "bot" ? "Bot" : "Channel"} ID<input type="number" min="1" placeholder={ad.placement === "bot" ? "All eligible bots" : "All public channels"} value={ad.target || ""} onChange={e => patch(i, { target: Number(e.target.value) })} /></label>
        <label>Title<input maxLength={64} value={ad.title} onChange={e => patch(i, { title: e.target.value })} /></label>
        <label>Button label<input maxLength={32} placeholder="Open" value={ad.button || ""} onChange={e => patch(i, { button: e.target.value })} /></label>
        <label className="wide">Message<textarea maxLength={512} rows={3} value={ad.text} onChange={e => patch(i, { text: e.target.value })} /></label>
        <label className="wide">Destination<input type="url" placeholder="https://…" value={ad.url} onChange={e => patch(i, { url: e.target.value.trim() })} /></label>
        <small className="wide">For a photo or video, enter both IDs from a public channel post that allows forwarding.</small>
        <label>Media channel ID<input type="number" min="1" value={ad.mediaChannel || ""} onChange={e => patch(i, { mediaChannel: Number(e.target.value) })} /></label>
        <label>Media post ID<input type="number" min="1" value={ad.mediaPost || ""} onChange={e => patch(i, { mediaPost: Number(e.target.value) })} /></label>
        <label><input type="checkbox" checked={!!ad.recommended} onChange={e => patch(i, { recommended: e.target.checked })} /> Recommended label</label>
        <label><input type="checkbox" checked={!!ad.paused} onChange={e => patch(i, { paused: e.target.checked })} /> Pause campaign</label>
        <button className="btn" type="button" onClick={() => save(ads.filter((_, n) => n !== i))}>Remove campaign</button>
      </div>
    </details>)}
  </div>;
}
