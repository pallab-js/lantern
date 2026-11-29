import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createSession,
  getExchange,
  listEntries,
  listSessions,
  replaySend,
  saveDraft,
  type ReplayResult,
  type Session,
} from "../../lib/api";

function decode(raw: number[] | string | undefined): string {
  if (!raw) return "";
  if (typeof raw === "string") return raw;
  if (raw.length === 0) return "";
  return new TextDecoder().decode(Uint8Array.from(raw));
}

export function ReplayFeature() {
  const qc = useQueryClient();
  const [active, setActive] = useState<number | null>(null);
  const [draft, setDraft] = useState(
    "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n",
  );
  const [target, setTarget] = useState("example.com");
  const [port, setPort] = useState("80");
  const [tls, setTls] = useState(false);
  const [autoCL, setAutoCL] = useState(true);
  const [result, setResult] = useState<ReplayResult | null>(null);
  const [tab, setTab] = useState<"req" | "resp">("resp");

  const sessions = useQuery({ queryKey: ["sessions"], queryFn: listSessions });
  const entries = useQuery({
    queryKey: ["entries", active],
    queryFn: () => (active == null ? Promise.resolve([]) : listEntries(active)),
    enabled: active != null,
  });

  const history = useMemo(() => entries.data ?? [], [entries.data]);

  const send = () => {
    const bytes = new TextEncoder().encode(draft);
    void replaySend(target, port, tls, bytes, autoCL, active ?? 0).then((res) => {
      setResult(res);
      setTab("resp");
      void qc.invalidateQueries({ queryKey: ["entries", active] });
      void qc.invalidateQueries({ queryKey: ["sessions"] });
    });
  };

  const save = () => {
    const bytes = new TextEncoder().encode(draft);
    if (active != null) {
      void saveDraft(active, bytes);
      return;
    }
    void createSession({
      id: 0,
      collection: 0,
      name: `session-${target}`,
      host: target,
      port: Number(port) || 80,
      tls,
      draft: "",
    } as Session).then((id) => {
      void saveDraft(id, bytes);
      setActive(id);
      void qc.invalidateQueries({ queryKey: ["sessions"] });
    });
  };

  const openExchange = (id: number) => {
    void getExchange(id).then((ex) => {
      if (ex) setDraft(decode(ex.reqRaw));
    });
  };

  return (
    <div className="flex h-full">
      <div className="flex w-64 shrink-0 flex-col border-r border-border bg-card">
        <div className="flex items-center gap-2 border-b border-border px-3 py-2">
          <span className="text-xs font-medium">Sessions</span>
          <button type="button"
            onClick={() => setActive(null)}
            className="ml-auto rounded border border-border px-2 py-0.5 text-xs hover:bg-accent"
          >
            New
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {(sessions.data ?? []).map((s) => (
            <button type="button"
              key={s.id}
              onClick={() => setActive(s.id)}
              className={
                "block w-full border-b border-border px-3 py-2 text-left text-xs hover:bg-accent " +
                (active === s.id ? "bg-accent" : "")
              }
            >
              <div className="font-mono">{s.name || s.host}</div>
              <div className="text-muted-foreground">
                {s.host}:{s.port}
                {s.tls ? " (tls)" : ""}
              </div>
            </button>
          ))}
        </div>
        {active != null && history.length > 0 && (
          <div className="max-h-40 overflow-auto border-t border-border">
            <div className="px-3 py-1 text-[10px] uppercase text-muted-foreground">
              History
            </div>
            {history.map((id) => (
              <button type="button"
                key={id}
                onClick={() => openExchange(id)}
                className="block w-full px-3 py-1 text-left font-mono text-[11px] hover:bg-accent"
              >
                #{id}
              </button>
            ))}
          </div>
        )}
      </div>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2 text-xs">
          <input
            value={target}
            onChange={(e) => setTarget(e.target.value)}
            className="w-40 rounded border border-border bg-background px-2 py-0.5 font-mono"
            placeholder="host"
          />
          <input
            value={port}
            onChange={(e) => setPort(e.target.value)}
            className="w-16 rounded border border-border bg-background px-2 py-0.5 font-mono"
            placeholder="port"
          />
          <label className="flex items-center gap-1">
            <input type="checkbox" checked={tls} onChange={(e) => setTls(e.target.checked)} />
            TLS
          </label>
          <label className="flex items-center gap-1">
            <input
              type="checkbox"
              checked={autoCL}
              onChange={(e) => setAutoCL(e.target.checked)}
            />
            Auto CL
          </label>
          <div className="ml-auto flex gap-2">
            <button type="button"
              onClick={save}
              className="rounded border border-border px-2 py-0.5 hover:bg-accent"
            >
              Save
            </button>
            <button type="button"
              onClick={send}
              className="rounded-md bg-primary px-3 py-0.5 text-primary-foreground"
            >
              Send
            </button>
          </div>
        </div>

        <div className="flex items-center gap-1 border-b border-border bg-card px-3 py-1 text-xs">
          <button type="button"
            onClick={() => setTab("req")}
            className={"rounded px-2 py-0.5 " + (tab === "req" ? "bg-accent" : "")}
          >
            Request
          </button>
          <button type="button"
            onClick={() => setTab("resp")}
            className={"rounded px-2 py-0.5 " + (tab === "resp" ? "bg-accent" : "")}
          >
            Response{result ? ` (${result.code})` : ""}
          </button>
          {result && (
            <span className="ml-auto text-muted-foreground">
              {result.roundtripMs} ms
            </span>
          )}
        </div>

        {tab === "req" ? (
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            spellCheck={false}
            className="min-h-0 flex-1 resize-none bg-background p-3 font-mono text-xs text-foreground focus:outline-none"
          />
        ) : (
          <pre className="min-h-0 flex-1 overflow-auto bg-background p-3 font-mono text-xs text-foreground">
            {result ? decode(result.respRaw) : "No response yet."}
          </pre>
        )}
      </div>
    </div>
  );
}