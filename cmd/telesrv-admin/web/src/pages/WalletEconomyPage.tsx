import { useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import { Alert, SectionHead } from "../components/ui";
import type { WalletLedgerDay, WalletLedgerEntry } from "../types";

const ledgerPageSize = 50;

function grams(amount: string) {
  const units = BigInt(amount);
  const whole = (units / 1_000_000_000n).toLocaleString();
  const fraction = String(units % 1_000_000_000n).padStart(9, "0").replace(/0+$/, "");
  return fraction ? `${whole}.${fraction}` : whole;
}

export function DailyWalletActivity({ openLedger }: { openLedger?: () => void }) {
  const [days, setDays] = useState<WalletLedgerDay[]>();
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    api.walletDaily().then(
      rows => { if (active) setDays(rows); },
      err => { if (active) setError(errorMessage(err)); }
    );
    return () => { active = false; };
  }, []);

  return (
    <section className="overview-card">
      <header className="overview-card-head overview-card-head--wrap">
        <h2>Daily Test GRAM transactions</h2>
        <span className="overview-card-hint">Last 14 days, UTC</span>
        {openLedger && <button className="btn" type="button" onClick={openLedger}>Open ledger</button>}
      </header>
      {error && <Alert>{error}</Alert>}
      {!days && !error && <p role="status">Loading wallet transactions…</p>}
      {days && (
        <div className="table-wrap overview-daily">
          <table className="data-table">
            <thead><tr>
              <th>Day</th><th className="num">Transactions</th><th className="num">Transfers</th>
              <th className="num">GRAM transferred</th><th className="num">Credits</th><th className="num">GRAM credited</th>
            </tr></thead>
            <tbody>
              {days.map(day => (
                <tr key={day.day}>
                  <th scope="row">{day.day}</th><td className="num">{day.transfers + day.credits}</td>
                  <td className="num">{day.transfers}</td><td className="num">{grams(day.transferred)}</td>
                  <td className="num">{day.credits}</td><td className="num">{grams(day.credited)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

type CreditPreview = { id: string; userID: string; username: string; balance: string };

export function WalletEconomyPage() {
  const [username, setUsername] = useState("");
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const [preview, setPreview] = useState<CreditPreview>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [entries, setEntries] = useState<WalletLedgerEntry[]>();
  const [hasMore, setHasMore] = useState(false);
  const [offset, setOffset] = useState(0);
  const [ledgerError, setLedgerError] = useState("");
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    let active = true;
    setEntries(undefined);
    setLedgerError("");
    api.walletLedger(offset).then(
      result => {
        if (!active) return;
        setEntries(result.entries ?? []);
        setHasMore(result.has_more);
      },
      err => { if (active) setLedgerError(errorMessage(err)); }
    );
    return () => { active = false; };
  }, [offset, revision]);

  async function submitCredit() {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await api.action("/api/actions/credit-test-grams", {
        username,
        amount,
        reason,
        confirm: Boolean(preview),
        command_id: preview?.id,
        user_id: preview?.userID
      });
      if (preview) {
        setNotice(`Credited ${amount} Test GRAM to @${preview.username}. New balance ${result.details?.balance} Test GRAM.`);
        setPreview(undefined);
        setAmount("");
        setReason("");
        setOffset(0);
        setRevision(value => value + 1);
      } else {
        const { user_id: userID, username: recipient, balance } = result.details ?? {};
        if (typeof userID !== "string" || typeof recipient !== "string" || typeof balance !== "string") {
          throw new Error("The server did not return the wallet credit preview.");
        }
        setPreview({ id: result.command_id, userID, username: recipient, balance });
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="overview">
      <section className="overview-card">
        <SectionHead title="Credit Test GRAM" text="Add server-only funds to a user’s Money balance." />
        <form onSubmit={event => { event.preventDefault(); void submitCredit(); }}>
          <label className="form-field">
            <span>Username</span>
            <input value={username} onChange={event => setUsername(event.target.value)} placeholder="@username" maxLength={33} required disabled={busy || Boolean(preview)} />
          </label>
          <label className="form-field">
            <span>Amount in Test GRAM</span>
            <input value={amount} onChange={event => setAmount(event.target.value)} inputMode="decimal" placeholder="10" maxLength={24} required disabled={busy || Boolean(preview)} />
          </label>
          <label className="form-field">
            <span>Reason</span>
            <textarea value={reason} onChange={event => setReason(event.target.value)} rows={2} maxLength={1024} required disabled={busy || Boolean(preview)} />
          </label>
          {error && <Alert>{error}</Alert>}
          {notice && <p role="status">{notice}</p>}
          {preview && <p role="status">Credit {amount} Test GRAM to <strong>@{preview.username}</strong> ({preview.userID}). Estimated balance {preview.balance} Test GRAM.</p>}
          <div className="section-action">
            {preview && <button className="btn" type="button" disabled={busy} onClick={() => { setPreview(undefined); setError(""); }}>Edit</button>}
            <button className="btn primary" type="submit" disabled={busy || !username.trim() || !amount.trim() || !reason.trim()}>
              {preview ? "Confirm credit" : "Preview credit"}
            </button>
          </div>
        </form>
      </section>

      <section className="overview-card">
        <SectionHead title="Wallet transactions" text="Server credits and transfers between wallets." />
        {ledgerError && <Alert>{ledgerError}</Alert>}
        {!entries && !ledgerError && <p role="status">Loading wallet transactions…</p>}
        {entries?.length === 0 && <p>No wallet transactions yet.</p>}
        {entries && entries.length > 0 && (
          <div className="table-wrap">
            <table className="data-table">
              <thead><tr><th>Time</th><th>From</th><th>To</th><th className="num">Test GRAM</th><th>Admin</th><th>Reason</th></tr></thead>
              <tbody>
                {entries.map(entry => (
                  <tr key={entry.id}>
                    <td>{new Date(entry.date).toLocaleString()}</td><td>{entry.from}</td><td>{entry.to}</td>
                    <td className="num">{grams(entry.amount)}</td><td>{entry.actor ?? "—"}</td><td>{entry.reason ?? "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {(offset > 0 || hasMore) && (
          <div className="section-action">
            <button className="btn" type="button" onClick={() => setOffset(offset - ledgerPageSize)} disabled={offset === 0}>Newer</button>
            <button className="btn" type="button" onClick={() => setOffset(offset + ledgerPageSize)} disabled={!entries || !hasMore}>Older</button>
          </div>
        )}
      </section>
    </div>
  );
}
