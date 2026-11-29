import { useEffect, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";
import {
  automateCancel,
  automatePause,
  automateResume,
  automateStart,
  createAutomateSession,
  isDesktop,
  listAutomateResults,
  listAutomateSessions,
  type AutomateConfig,
  type AutomateProgress,
  type AutomateResult,
} from "../../lib/api";

function toB64(s: string): string {
  const bytes = new TextEncoder().encode(s);
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}

export function AutomateFeature() {
  const qc = useQueryClient();
  const [template, setTemplate] = useState(
    "GET /?id=§id§ HTTP/1.1\r\nHost: example.com\r\n\r\n",
  );
  const [host, setHost] = useState("example.com");
  const [port, setPort] = useState("80");
  const [tls, setTls] = useState(false);
  const [strategy, setStrategy] = useState("parallel");
  const [concurrency, setConcurrency] = useState(5);
  const [delayMs, setDelayMs] = useState(0);
  const [values, setValues] = useState("1\n2\n3");
  const [processor, setProcessor] = useState("identity");
  const [matchRegex, setMatchRegex] = useState("");
  const [grep, setGrep] = useState("");
  const [taskID, setTaskID] = useState<number | null>(null);
  const [progress, setProgress] = useState<AutomateProgress | null>(null);
  const [running, setRunning] = useState(false);

  const sessions = useQuery({ queryKey: ["automateSessions"], queryFn: listAutomateSessions });
  const results = useQuery({
    queryKey: ["automateResults", taskID],
    queryFn: () => (taskID == null ? Promise.resolve([]) : listAutomateResults(taskID)),
    enabled: taskID != null,
  });

  useEffect(() => {
    if (!isDesktop) return;
    const off = Events.On("automate", (ev) => {
      const p = ev.data as unknown as AutomateProgress;
      setProgress(p);
      if (p.done >= p.total) {
        setRunning(false);
        void qc.invalidateQueries({ queryKey: ["automateResults", p.taskId] });
      }
    });
    return () => off();
  }, [qc]);

  const cfg = (): AutomateConfig =>
    ({
      Host: host,
      Port: port,
      TLS: tls,
      Template: toB64(template),
      Strategy: strategy,
      Payload: {
        Lists: {},
        Values: values.split("\n").map((s) => s.trim()).filter(Boolean),
        Range: null,
        File: "",
        Processor: processor,
      },
      Concurrency: concurrency,
      DelayMs: delayMs,
      MatchRegex: matchRegex,
    }) as unknown as AutomateConfig;

  const start = () => {
    setProgress(null);
    setRunning(true);
    void automateStart(cfg()).then((id) => {
      setTaskID(id);
      if (id < 0) {
        setRunning(false);
        return;
      }
      void qc.invalidateQueries({ queryKey: ["automateSessions"] });
    });
  };

  const save = () => {
    void createAutomateSession({
      id: 0,
      name: `session-${host}`,
      template: toB64(template),
      host,
      port: Number(port) || 80,
      tls,
      strategy,
      payloadCfg: JSON.stringify(cfg().Payload),
      concurrency,
      delayMs,
    } as never).then(() => qc.invalidateQueries({ queryKey: ["automateSessions"] }));
  };

  const items: AutomateResult[] = results.data ?? [];

  const avgLen = useMemo(() => {
    if (items.length === 0) return 0;
    return items.reduce((a, r) => a + r.length, 0) / items.length;
  }, [items]);

  const filtered = useMemo(() => {
    if (!grep) return items;
    let re: RegExp;
    try {
      re = new RegExp(grep, "i");
    } catch {
      return items;
    }
    return items.filter((r) => re.test(r.payloads) || re.test(String(r.code)));
  }, [items, grep]);

  const pct = progress && progress.total > 0 ? (progress.done / progress.total) * 100 : 0;

  return (
    <div className="flex h-full">
      <div className="flex w-80 shrink-0 flex-col border-r border-border bg-card">
        <div className="border-b border-border px-3 py-2 text-sm font-medium">Configuration</div>
        <div className="min-h-0 flex-1 space-y-1 overflow-auto p-3 text-xs">
          <div className="flex gap-1">
            <input
              value={host}
              onChange={(e) => setHost(e.target.value)}
              placeholder="host"
              className="w-32 rounded border border-border bg-background px-2 py-1 font-mono"
            />
            <input
              value={port}
              onChange={(e) => setPort(e.target.value)}
              placeholder="port"
              className="w-16 rounded border border-border bg-background px-2 py-1 font-mono"
            />
            <label className="flex items-center gap-1">
              <input type="checkbox" checked={tls} onChange={(e) => setTls(e.target.checked)} />
              TLS
            </label>
          </div>
          <textarea
            value={template}
            onChange={(e) => setTemplate(e.target.value)}
            spellCheck={false}
            className="h-32 w-full resize-none rounded border border-border bg-background p-2 font-mono"
          />
          <div className="flex gap-1">
            <select
              value={strategy}
              onChange={(e) => setStrategy(e.target.value)}
              className="flex-1 rounded border border-border bg-background px-2 py-1"
            >
              <option value="sequential">sequential</option>
              <option value="parallel">parallel</option>
              <option value="matrix">matrix</option>
            </select>
            <input
              type="number"
              value={concurrency}
              onChange={(e) => setConcurrency(Number(e.target.value))}
              className="w-16 rounded border border-border bg-background px-2 py-1"
            />
            <input
              type="number"
              value={delayMs}
              onChange={(e) => setDelayMs(Number(e.target.value))}
              className="w-16 rounded border border-border bg-background px-2 py-1"
              title="delay ms"
            />
          </div>
          <textarea
            value={values}
            onChange={(e) => setValues(e.target.value)}
            placeholder="payload values (one per line)"
            className="h-24 w-full resize-none rounded border border-border bg-background p-2 font-mono"
          />
          <select
            value={processor}
            onChange={(e) => setProcessor(e.target.value)}
            className="w-full rounded border border-border bg-background px-2 py-1"
          >
            <option value="identity">identity</option>
            <option value="base64">base64</option>
            <option value="urlencode">urlencode</option>
          </select>
          <input
            value={matchRegex}
            onChange={(e) => setMatchRegex(e.target.value)}
            placeholder="match regex (optional)"
            className="w-full rounded border border-border bg-background px-2 py-1 font-mono"
          />
          <div className="flex gap-1 pt-1">
            <button type="button"
              onClick={start}
              disabled={running}
              className="flex-1 rounded-md bg-primary px-2 py-1 text-primary-foreground disabled:opacity-50"
            >
              Start
            </button>
            <button type="button"
              onClick={save}
              className="rounded border border-border px-2 py-1 hover:bg-accent"
            >
              Save
            </button>
          </div>
          {taskID != null && (
            <div className="flex gap-1">
              <button type="button"
                onClick={() => void automatePause(taskID)}
                className="flex-1 rounded border border-border px-2 py-1 hover:bg-accent"
              >
                Pause
              </button>
              <button type="button"
                onClick={() => void automateResume(taskID)}
                className="flex-1 rounded border border-border px-2 py-1 hover:bg-accent"
              >
                Resume
              </button>
              <button type="button"
                onClick={() => {
                  void automateCancel(taskID);
                  setRunning(false);
                }}
                className="flex-1 rounded border border-border px-2 py-1 text-destructive hover:bg-accent"
              >
                Cancel
              </button>
            </div>
          )}
          {sessions.data && sessions.data.length > 0 && (
            <div className="pt-2 text-[10px] uppercase text-muted-foreground">Saved</div>
          )}
          {(sessions.data ?? []).map((s) => (
            <div key={s.id} className="truncate text-[11px] text-muted-foreground">
              {s.name} · {s.host}
            </div>
          ))}
        </div>
      </div>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2 text-xs">
          <span className="font-medium">Results</span>
          {progress && (
            <span className="text-muted-foreground">
              {progress.done}/{progress.total}
            </span>
          )}
          <input
            value={grep}
            onChange={(e) => setGrep(e.target.value)}
            placeholder="grep regex"
            className="ml-auto w-40 rounded border border-border bg-background px-2 py-0.5 font-mono"
          />
        </div>
        {progress && (
          <div className="h-1 bg-muted">
            <div className="h-1 bg-primary transition-all" style={{ width: `${pct}%` }} />
          </div>
        )}
        <div className="min-h-0 flex-1 overflow-auto">
          {filtered.length === 0 ? (
            <div className="p-4 text-sm text-muted-foreground">No results yet.</div>
          ) : (
            filtered.map((r) => {
              const outlier = avgLen > 0 && Math.abs(r.length - avgLen) / avgLen > 0.5;
              return (
                <div
                  key={r.id}
                  className={
                    "flex items-center gap-2 border-b border-border px-3 py-1 font-mono text-xs " +
                    (outlier ? "bg-warning/10" : "")
                  }
                >
                  <span className="w-10 text-muted-foreground">#{r.requestId}</span>
                  <span className="w-12">{r.code}</span>
                  <span className="w-16 text-muted-foreground">{r.length}b</span>
                  <span className="w-16 text-muted-foreground">{r.roundtripMs}ms</span>
                  {r.matched && (
                    <span className="rounded bg-success/20 px-1 text-[10px] text-success">
                      match
                    </span>
                  )}
                  <span className="truncate text-muted-foreground">{r.payloads}</span>
                </div>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}