import { useEffect, useMemo, useRef, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  getExchange,
  search,
  proxyStatus,
  startProxy,
  stopProxy,
  listPresets,
  savePreset,
  exportTraffic,
  listWSMessages,
  replayWSFrame,
  getSettings,
  type ExchangeMeta,
  type Preset,
} from "../../lib/api";
import { defaultSettings, toProxyConfig } from "../../lib/settings";
import { useTrafficInvalidate } from "../../lib/useTrafficInvalidate";
import { useUIStore } from "../../lib/store";

const PAGE = 200;

function statusColor(code: number): string {
  if (code >= 500) return "text-destructive";
  if (code >= 400) return "text-warning";
  if (code >= 300) return "text-info";
  if (code >= 200) return "text-success";
  return "text-muted-foreground";
}

function fmtTime(ms: number): string {
  return new Date(ms).toLocaleTimeString();
}

function download(text: string): void {
  const blob = new Blob([text], { type: "text/plain" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `lantern-export-${Date.now()}.txt`;
  a.click();
  URL.revokeObjectURL(url);
}

export function HistoryFeature() {
  useTrafficInvalidate();
  const [selected, setSelected] = useState<number | null>(null);
  const [query, setQuery] = useState("");
  const [scopeOnly, setScopeOnly] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const historyHost = useUIStore((s) => s.historyHost);
  const setHistoryHost = useUIStore((s) => s.setHistoryHost);
  const parentRef = useRef<HTMLDivElement | null>(null);
  const exportRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!exportOpen) return;
    const onPointer = (e: MouseEvent) => {
      if (!exportRef.current?.contains(e.target as Node)) setExportOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setExportOpen(false);
    };
    document.addEventListener("mousedown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [exportOpen]);

  const proxy = useQuery({ queryKey: ["proxyStatus"], queryFn: proxyStatus });
  const settings = useQuery({ queryKey: ["settings"], queryFn: getSettings });

  // Auto-start the proxy once, using the persisted listener configuration.
  useEffect(() => {
    if (!proxy.isFetched || !settings.isFetched) return;
    if (!settings.data?.autoStartProxy) return;
    if (!proxy.data?.running) {
      void startProxy(toProxyConfig(settings.data)).then(() => proxy.refetch());
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [proxy.isFetched, settings.isFetched]);

  const q = useInfiniteQuery({
    queryKey: ["history", query],
    queryFn: ({ pageParam }) => search(query, pageParam as number, PAGE),
    initialPageParam: 0,
    getNextPageParam: (last) =>
      last.length === PAGE ? last[last.length - 1].id : undefined,
  });

  const presets = useQuery({ queryKey: ["presets"], queryFn: listPresets });

  const rows = useMemo<ExchangeMeta[]>(() => {
    let all = q.data?.pages.flat() ?? [];
    if (historyHost) all = all.filter((r) => r.host === historyHost);
    return scopeOnly ? all.filter((r) => r.inScope) : all;
  }, [q.data, scopeOnly, historyHost]);

  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => 28,
    overscan: 24,
  });

  const detail = useQuery({
    queryKey: ["exchange", selected],
    queryFn: () => getExchange(selected as number),
    enabled: selected != null,
  });

  const wsQ = useQuery({
    queryKey: ["ws", selected],
    queryFn: () => (selected == null ? Promise.resolve([]) : listWSMessages(selected)),
    enabled: selected != null,
  });

  const toggleProxy = () => {
    if (proxy.data?.running) {
      void stopProxy().then(() => proxy.refetch());
    } else {
      void startProxy(toProxyConfig(settings.data ?? defaultSettings())).then(() => proxy.refetch());
    }
  };

  const items = virtualizer.getVirtualItems();
  const lastIndex = rows.length - 1;

  return (
    <div className="flex h-full">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2 text-sm">
          <button type="button"
            onClick={toggleProxy}
            className={
              "rounded-md px-3 py-1 text-xs font-medium " +
              (proxy.data?.running
                ? "bg-destructive/20 text-destructive"
                : "bg-success/20 text-success")
            }
          >
            {proxy.data?.running ? "Stop proxy" : "Start proxy"}
          </button>
          <span className="text-muted-foreground">
            {proxy.data?.running ? proxy.data.addr : "proxy down"}
          </span>
          <label className="ml-2 flex items-center gap-1 text-xs text-muted-foreground">
            <input
              type="checkbox"
              checked={scopeOnly}
              onChange={(e) => setScopeOnly(e.target.checked)}
            />
            in scope only
          </label>
          <span className="ml-auto text-xs text-muted-foreground">
            {rows.length} rows
          </span>
        </div>

        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2">
          <input
            aria-label="Filter traffic"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={'HTTPQL: req.host = "x" AND resp.code = 200'}
            className="min-w-0 flex-1 rounded-md border border-input bg-background px-2 py-1 font-mono text-xs text-foreground placeholder:text-muted-foreground focus:outline-none focus:ring-1 focus:ring-ring"
          />
          {query && (
            <button type="button"
              onClick={() => setQuery("")}
              className="rounded-md border border-border px-2 py-1 text-xs text-muted-foreground hover:bg-accent"
            >
              clear
            </button>
          )}
          <button type="button"
            onClick={() => {
              if (!query.trim()) return;
              void savePreset(`preset-${Date.now()}`, "", query).then(() =>
                presets.refetch(),
              );
            }}
            className="rounded-md border border-border px-2 py-1 text-xs text-muted-foreground hover:bg-accent"
          >
            Save preset
          </button>
          <div className="relative" ref={exportRef}>
            <button
              type="button"
              onClick={() => setExportOpen((v) => !v)}
              aria-haspopup="menu"
              aria-expanded={exportOpen}
              className="rounded-md border border-border px-2 py-1 text-xs text-muted-foreground hover:bg-accent"
            >
              Export ▾
            </button>
            {exportOpen && (
              <div
                role="menu"
                className="absolute right-0 z-10 mt-1 w-32 rounded-md border border-border bg-card p-1 text-xs shadow"
              >
                {["curl", "har", "raw", "markdown"].map((k) => (
                  <button
                    type="button"
                    role="menuitem"
                    key={k}
                    onClick={() => {
                      setExportOpen(false);
                      void exportTraffic(k, selected != null ? [selected] : []).then(download);
                    }}
                    className="block w-full rounded px-2 py-1 text-left hover:bg-accent"
                  >
                    {k}
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>

        {historyHost && (
          <div className="flex items-center gap-2 border-b border-border bg-accent/40 px-3 py-1 text-xs">
            <span className="text-muted-foreground">Host filter:</span>
            <span className="font-mono">{historyHost}</span>
            <button type="button"
              onClick={() => setHistoryHost("")}
              aria-label="Clear host filter"
              className="ml-auto rounded border border-border px-2 py-1 hover:bg-accent"
            >
              clear
            </button>
          </div>
        )}

        {q.error && (
          <div className="border-b border-border bg-destructive/10 px-3 py-1 text-xs text-destructive">
            {String((q.error as Error)?.message ?? q.error)}
          </div>
        )}

        {presets.data && presets.data.length > 0 && (
          <div className="flex gap-1 overflow-x-auto border-b border-border bg-card px-3 py-1">
            {presets.data.map((p: Preset) => (
              <button type="button"
                key={p.id}
                onClick={() => setQuery(p.expr)}
                title={p.expr}
                className="whitespace-nowrap rounded-full border border-border px-2 py-0.5 text-xs text-muted-foreground hover:bg-accent"
              >
                {p.name}
              </button>
            ))}
          </div>
        )}

        <div className="grid grid-cols-[3rem_4rem_1fr_1.5fr_4rem_5rem_7rem] gap-2 border-b border-border px-3 py-1 text-xs font-medium text-muted-foreground">
          <span>ID</span>
          <span>M</span>
          <span>Host</span>
          <span>Path</span>
          <span>Code</span>
          <span>Len</span>
          <span>Time</span>
        </div>

        <div ref={parentRef} className="min-h-0 flex-1 overflow-auto">
          {q.isLoading ? (
            <div className="p-4 text-sm text-muted-foreground">Loading…</div>
          ) : rows.length === 0 ? (
            <div className="p-4 text-sm text-muted-foreground">
              No traffic yet. Start the proxy and browse a site.
            </div>
          ) : (
            <div
              style={{
                height: virtualizer.getTotalSize() + (q.hasNextPage ? 32 : 0),
                position: "relative",
              }}
            >
              {items.map((vi) => {
                const r = rows[vi.index];
                return (
                  <button
                    type="button"
                    key={r.id}
                    onClick={() => setSelected(r.id)}
                    style={{
                      position: "absolute",
                      top: 0,
                      left: 0,
                      width: "100%",
                      height: vi.size,
                      transform: `translateY(${vi.start}px)`,
                    }}
                    className={
                      "grid grid-cols-[3rem_4rem_1fr_1.5fr_4rem_5rem_7rem] items-center gap-2 px-3 text-left text-xs hover:bg-accent " +
                      (selected === r.id ? "bg-accent" : "")
                    }
                  >
                    <span className="text-muted-foreground">{r.id}</span>
                    <span className="font-mono">{r.method}</span>
                    <span className="truncate">{r.host}</span>
                    <span className="truncate text-muted-foreground">
                      {r.path}
                    </span>
                    <span className={statusColor(r.code)}>{r.code || ""}</span>
                    <span className="text-muted-foreground">{r.respLen}</span>
                    <span className="text-muted-foreground">
                      {fmtTime(r.createdMs)}
                    </span>
                  </button>
                );
              })}
              {q.hasNextPage && items.length > 0 && items[items.length - 1].index >= lastIndex - 5 && (
                <button
                  type="button"
                  onClick={() => q.fetchNextPage()}
                  style={{
                    position: "absolute",
                    top: virtualizer.getTotalSize(),
                    left: 0,
                    width: "100%",
                    height: 32,
                  }}
                  className="text-center text-xs text-muted-foreground hover:bg-accent"
                >
                  {q.isFetchingNextPage ? "Loading…" : "Load more"}
                </button>
              )}
            </div>
          )}
        </div>
      </div>

      <aside className="flex w-[42%] min-w-[280px] flex-col border-l border-border bg-card">
        <div className="border-b border-border px-3 py-2 text-sm font-medium">
          {selected != null ? `Exchange #${selected}` : "Request / Response"}
        </div>
        {selected == null ? (
          <div className="p-4 text-sm text-muted-foreground">
            Select a row to inspect the raw request and response.
          </div>
        ) : detail.isLoading ? (
          <div className="p-4 text-sm text-muted-foreground">Loading…</div>
        ) : detail.data ? (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-auto p-3">
              <pre className="whitespace-pre-wrap break-all font-mono text-xs">
                {new TextDecoder().decode(detail.data.reqRaw)}
              </pre>
            </div>
            <div className="min-h-0 flex-1 overflow-auto border-t border-border p-3">
              <pre className="whitespace-pre-wrap break-all font-mono text-xs">
                {new TextDecoder().decode(detail.data.respRaw)}
              </pre>
            </div>
            {wsQ.data && wsQ.data.length > 0 && (
              <div className="max-h-48 overflow-auto border-t border-border">
                <div className="sticky top-0 bg-card px-3 py-1 text-[10px] uppercase text-muted-foreground">
                  WebSocket frames
                </div>
                {wsQ.data.map((m) => (
                  <div
                    key={m.id}
                    className="flex items-center gap-2 border-b border-border px-3 py-1 font-mono text-[11px]"
                  >
                    <span
                      className={
                        "rounded px-1 text-[10px] " +
                        (m.dir === "c2s"
                          ? "bg-info/20 text-info"
                          : "bg-success/20 text-success")
                      }
                    >
                      {m.dir}
                    </span>
                    <span className="text-muted-foreground">op {m.opcode}</span>
                    <span className="truncate">
                      {new TextDecoder().decode(Uint8Array.from(m.data))}
                    </span>
                    <button type="button"
                      onClick={() => {
                        if (selected != null) {
                          void replayWSFrame(selected, m.id);
                        }
                      }}
                      className="ml-auto shrink-0 rounded border border-border px-1 hover:bg-accent"
                    >
                      replay
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        ) : (
          <div className="p-4 text-sm text-muted-foreground">Not found.</div>
        )}
      </aside>
    </div>
  );
}