import { type ReactNode, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  caCertPEM,
  dataDir,
  getSettings,
  pruneHistory,
  proxyStatus,
  saveSettings,
  storageInfo,
  vacuum,
  version,
  type Settings,
} from "../../lib/api";
import {
  defaultSettings,
  formatBytes,
  formatPassThrough,
  normalizeSettings,
  parsePassThrough,
  validateSettings,
} from "../../lib/settings";
import { useUIStore } from "../../lib/store";

function Section({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: ReactNode;
}) {
  return (
    <section className="rounded-lg border border-border bg-card p-4">
      <h2 className="text-sm font-semibold text-foreground">{title}</h2>
      {description && (
        <p className="mt-1 text-xs text-muted-foreground">{description}</p>
      )}
      <div className="mt-4 space-y-3">{children}</div>
    </section>
  );
}

function Field({
  label,
  hint,
  error,
  children,
}: {
  label: string;
  hint?: string;
  error?: string;
  children: ReactNode;
}) {
  return (
    <label className="block text-xs text-foreground">
      <span className="mb-1 block font-medium">{label}</span>
      {children}
      {error ? (
        <span className="mt-1 block text-destructive">{error}</span>
      ) : hint ? (
        <span className="mt-1 block text-muted-foreground">{hint}</span>
      ) : null}
    </label>
  );
}

const inputClass =
  "w-full rounded border border-border bg-background px-2 py-1 font-mono text-xs text-foreground";

function download(text: string, filename: string): void {
  const blob = new Blob([text], { type: "text/plain" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

export function SettingsFeature() {
  const qc = useQueryClient();
  const setTheme = useUIStore((s) => s.setTheme);
  const settingsQ = useQuery({ queryKey: ["settings"], queryFn: getSettings });
  const storageQ = useQuery({ queryKey: ["storageInfo"], queryFn: storageInfo });
  const proxyQ = useQuery({ queryKey: ["proxyStatus"], queryFn: proxyStatus });
  const caQ = useQuery({ queryKey: ["caCert"], queryFn: caCertPEM });
  const dirQ = useQuery({ queryKey: ["dataDir"], queryFn: dataDir });
  const verQ = useQuery({ queryKey: ["version"], queryFn: version });

  const [draft, setDraft] = useState<Settings | null>(null);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState("");
  const [confirm, setConfirm] = useState<"prune" | "vacuum" | null>(null);

  const saved = normalizeSettings(settingsQ.data ?? defaultSettings());
  const current = draft ?? saved;
  const errors = validateSettings(current);
  const hasErrors = Object.keys(errors).length > 0;
  const changed = JSON.stringify(current) !== JSON.stringify(saved);

  const update = <K extends keyof Settings>(key: K, value: Settings[K]) => {
    setDraft({ ...current, [key]: value });
  };

  const refreshAfterDataChange = () => {
    void qc.invalidateQueries({ queryKey: ["storageInfo"] });
    void qc.invalidateQueries({ queryKey: ["history"] });
  };

  const save = async () => {
    const next = normalizeSettings(current);
    if (Object.keys(validateSettings(next)).length > 0) return;
    setSaving(true);
    setNotice("");
    try {
      await saveSettings(next);
      qc.setQueryData(["settings"], next);
      setDraft(null);
      setTheme(next.theme);
      void qc.invalidateQueries({ queryKey: ["proxyConfig"] });
      void qc.invalidateQueries({ queryKey: ["proxyStatus"] });
      setNotice("Settings saved. Proxy listener changes were applied.");
    } catch (err) {
      setNotice(`Save failed: ${String(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const runPrune = async () => {
    setConfirm(null);
    try {
      const next = normalizeSettings(current);
      if (Object.keys(validateSettings(next)).length > 0) {
        setNotice("Fix the highlighted settings before pruning.");
        return;
      }
      // The backend prunes using saved settings, so persist pending edits first.
      if (JSON.stringify(next) !== JSON.stringify(saved)) {
        await saveSettings(next);
        qc.setQueryData(["settings"], next);
        setDraft(null);
        setTheme(next.theme);
        void qc.invalidateQueries({ queryKey: ["proxyStatus"] });
      }
      const removed = await pruneHistory();
      setNotice(`Removed ${removed} old exchange${removed === 1 ? "" : "s"}.`);
      refreshAfterDataChange();
    } catch (err) {
      setNotice(`Prune failed: ${String(err)}`);
    }
  };

  const runVacuum = async () => {
    setConfirm(null);
    try {
      await vacuum();
      setNotice("Project database compacted.");
      refreshAfterDataChange();
    } catch (err) {
      setNotice(`Vacuum failed: ${String(err)}`);
    }
  };

  const caPath = dirQ.data ? `${dirQ.data}/ca/ca.crt` : "<user-config>/lantern/ca/ca.crt";
  const pem = caQ.data ?? "";

  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto max-w-3xl space-y-4 p-6">
        <div className="flex items-start gap-3">
          <div className="min-w-0 flex-1">
            <h1 className="text-lg font-semibold">Settings</h1>
            <p className="text-xs text-muted-foreground">
              Local preferences for the proxy, certificate, traffic retention and
              appearance. Nothing here is sent anywhere.
            </p>
          </div>
          {changed && (
            <button
              type="button"
              onClick={() => {
                setDraft(null);
                setTheme(saved.theme);
                setNotice("Unsaved changes discarded.");
              }}
              className="rounded-md border border-border px-3 py-1.5 text-xs text-muted-foreground hover:bg-accent"
            >
              Discard
            </button>
          )}
          <button
            type="button"
            onClick={() => void save()}
            disabled={!changed || hasErrors || saving}
            className="rounded-md bg-primary px-3 py-1.5 text-xs font-medium text-primary-foreground disabled:opacity-50"
          >
            {saving ? "Saving…" : "Save settings"}
          </button>
        </div>

        {notice && (
          <div role="status" className="rounded-md border border-border bg-accent px-3 py-2 text-xs">
            {notice}
          </div>
        )}

        <Section
          title="Proxy"
          description="Listener changes restart a running proxy. 127.0.0.1 is the safe default; exposing the listener on another interface is your choice."
        >
          <Field
            label="Listen address"
            error={errors.listenAddr}
            hint="host:port used by the browser's proxy settings"
          >
            <input
              aria-label="Listen address"
              className={inputClass}
              value={current.listenAddr}
              onChange={(e) => update("listenAddr", e.target.value)}
            />
          </Field>
          <Field
            label="Upstream proxy (optional)"
            error={errors.upstream}
            hint="Forward traffic through another proxy at host:port"
          >
            <input
              aria-label="Upstream proxy"
              className={inputClass}
              value={current.upstream}
              onChange={(e) => update("upstream", e.target.value)}
              placeholder="127.0.0.1:8888"
            />
          </Field>
          <Field
            label="Pass-through hosts"
            hint="One glob per line; matching hosts bypass TLS interception"
          >
            <textarea
              aria-label="Pass-through hosts"
              className={`${inputClass} h-20 resize-y`}
              value={formatPassThrough(current.passThrough)}
              onChange={(e) => update("passThrough", parsePassThrough(e.target.value))}
              placeholder={"*.example.com\nlocalhost"}
            />
          </Field>
          <Field
            label="Maximum stored body size (bytes)"
            error={errors.maxBodySize}
            hint="0 keeps full bodies; larger bodies are truncated in the database"
          >
            <input
              aria-label="Maximum stored body size"
              type="number"
              min={0}
              className={inputClass}
              value={current.maxBodySize}
              onChange={(e) => update("maxBodySize", Number(e.target.value))}
            />
          </Field>
          <label className="flex items-center gap-2 text-xs">
            <input
              type="checkbox"
              checked={current.autoStartProxy}
              onChange={(e) => update("autoStartProxy", e.target.checked)}
            />
            Start the proxy when History opens
          </label>
          <p className="text-xs text-muted-foreground">
            Current status: {proxyQ.data?.running ? `running at ${proxyQ.data.addr}` : "stopped"}
          </p>
        </Section>

        <Section
          title="CA certificate"
          description="Install this certificate in your browser/OS trust store to inspect HTTPS traffic. The private key never leaves this machine."
        >
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => download(pem, "lantern-ca.crt")}
              disabled={!pem}
              className="rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground disabled:opacity-50"
            >
              Download CA certificate
            </button>
            <button
              type="button"
              onClick={() => {
                void navigator.clipboard?.writeText(pem);
                setNotice("CA certificate copied to clipboard.");
              }}
              disabled={!pem || !navigator.clipboard}
              className="rounded-md border border-border px-3 py-1.5 text-xs hover:bg-accent disabled:opacity-50"
            >
              Copy PEM
            </button>
          </div>
          <textarea
            aria-label="CA certificate PEM"
            readOnly
            value={pem}
            className={`${inputClass} h-28 resize-none`}
          />
          <p className="break-all font-mono text-[11px] text-muted-foreground">
            Certificate file: {caPath}
          </p>
        </Section>

        <Section
          title="Retention"
          description="Retention is off by default. Set a limit, then prune now or enable pruning at startup. Deleted traffic cannot be recovered."
        >
          <div className="grid grid-cols-2 gap-3">
            <Field label="Keep traffic for (days)" error={errors.retentionDays} hint="0 = forever">
              <input
                aria-label="Retention days"
                type="number"
                min={0}
                className={inputClass}
                value={current.retentionDays}
                onChange={(e) => update("retentionDays", Number(e.target.value))}
              />
            </Field>
            <Field label="Maximum exchanges" error={errors.retentionMaxRows} hint="0 = no row limit">
              <input
                aria-label="Maximum exchanges"
                type="number"
                min={0}
                className={inputClass}
                value={current.retentionMaxRows}
                onChange={(e) => update("retentionMaxRows", Number(e.target.value))}
              />
            </Field>
          </div>
          <label className="flex items-center gap-2 text-xs">
            <input
              type="checkbox"
              checked={current.pruneOnStart}
              onChange={(e) => update("pruneOnStart", e.target.checked)}
            />
            Apply retention when the project opens
          </label>

          <div className="rounded-md border border-border bg-background p-3 text-xs text-muted-foreground">
            <div className="break-all font-mono text-[11px]">{storageQ.data?.path || "No project yet"}</div>
            <div className="mt-1 flex gap-4">
              <span>{storageQ.data?.requests ?? 0} exchanges</span>
              <span>{formatBytes(storageQ.data?.sizeBytes ?? 0)} on disk</span>
            </div>
          </div>

          {confirm === "prune" ? (
            <div className="flex flex-wrap items-center gap-2 rounded-md border border-warning/40 bg-warning/10 p-2 text-xs">
              <span className="mr-auto">Delete matching traffic permanently?</span>
              <button type="button" onClick={() => void runPrune()} className="rounded bg-destructive px-2 py-1 text-destructive-foreground">
                Confirm prune
              </button>
              <button type="button" onClick={() => setConfirm(null)} className="rounded border border-border px-2 py-1">
                Cancel
              </button>
            </div>
          ) : (
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => setConfirm("prune")}
                disabled={current.retentionDays === 0 && current.retentionMaxRows === 0}
                className="rounded-md border border-border px-3 py-1.5 text-xs hover:bg-accent disabled:opacity-50"
              >
                Prune now
              </button>
              {confirm === "vacuum" ? (
                <>
                  <button type="button" onClick={() => void runVacuum()} className="rounded bg-destructive px-2 py-1 text-xs text-destructive-foreground">
                    Confirm compact
                  </button>
                  <button type="button" onClick={() => setConfirm(null)} className="rounded border border-border px-2 py-1 text-xs">
                    Cancel
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirm("vacuum")}
                  className="rounded-md border border-border px-3 py-1.5 text-xs hover:bg-accent"
                >
                  Compact database
                </button>
              )}
            </div>
          )}
        </Section>

        <Section title="Appearance" description="Theme changes are saved with the rest of your settings.">
          <div className="flex gap-2">
            {(["dark", "light"] as const).map((theme) => (
              <button
                type="button"
                key={theme}
                onClick={() => {
                  update("theme", theme);
                  setTheme(theme);
                }}
                aria-pressed={current.theme === theme}
                className={
                  "rounded-md border px-3 py-1.5 text-xs capitalize " +
                  (current.theme === theme
                    ? "border-primary bg-primary/10 text-primary"
                    : "border-border text-muted-foreground hover:bg-accent")
                }
              >
                {theme}
              </button>
            ))}
          </div>
        </Section>

        <Section title="About" description="Lantern is local-first and has no telemetry or cloud account.">
          <dl className="grid grid-cols-[9rem_1fr] gap-y-1 text-xs">
            <dt className="text-muted-foreground">Version</dt>
            <dd className="font-mono">{verQ.data ?? "…"}</dd>
            <dt className="text-muted-foreground">Data directory</dt>
            <dd className="break-all font-mono">{dirQ.data || "…"}</dd>
          </dl>
          <button
            type="button"
            onClick={() => {
              setDraft(defaultSettings());
              setTheme("dark");
              setNotice("Defaults loaded. Click Save settings to apply them.");
            }}
            className="rounded-md border border-border px-3 py-1.5 text-xs hover:bg-accent"
          >
            Restore defaults
          </button>
        </Section>
      </div>
    </div>
  );
}
