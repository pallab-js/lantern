import { useEffect, useMemo, useRef, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  getExchange,
  history,
  proxyStatus,
  startProxy,
  stopProxy,
  type ExchangeMeta,
  type ProxyConfig,
} from "../../lib/api";
import { useTrafficInvalidate } from "../../lib/useTrafficInvalidate";

const PAGE = 200;

const DEFAULT_PROXY_CONFIG: ProxyConfig = {
  ListenAddr: "127.0.0.1:8080",
  Upstream: "",
  MaxBodySize: 0,
  PassThrough: [],
  ProjectPath: "",
};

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

export function HistoryFeature() {
  useTrafficInvalidate();
  const [selected, setSelected] = useState<number | null>(null);
  const parentRef = useRef<HTMLDivElement | null>(null);

  const proxy = useQuery({ queryKey: ["proxyStatus"], queryFn: proxyStatus });

  // Auto-start the proxy once on mount.
  useEffect(() => {
    if (!proxy.isFetched) return;
    if (!proxy.data?.running) {
      void startProxy(DEFAULT_PROXY_CONFIG).then(() => proxy.refetch());
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [proxy.isFetched]);

  const q = useInfiniteQuery({
    queryKey: ["history"],
    queryFn: ({ pageParam }) => history(pageParam as number, PAGE, ""),
    initialPageParam: 0,
    getNextPageParam: (last) =>
      last.length === PAGE ? last[last.length - 1].id : undefined,
  });

  const rows = useMemo<ExchangeMeta[]>(
    () => q.data?.pages.flat() ?? [],
    [q.data],
  );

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

  const toggleProxy = () => {
    if (proxy.data?.running) {
      void stopProxy().then(() => proxy.refetch());
    } else {
      void startProxy(DEFAULT_PROXY_CONFIG).then(() => proxy.refetch());
    }
  };

  const items = virtualizer.getVirtualItems();
  const lastIndex = rows.length - 1;

  return (
    <div className="flex h-full">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2 text-sm">
          <button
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
          <span className="ml-auto text-xs text-muted-foreground">
            {rows.length} rows
          </span>
        </div>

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
              style={{ height: virtualizer.getTotalSize(), position: "relative" }}
            >
              {items.map((vi) => {
                const r = rows[vi.index];
                return (
                  <button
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
            </div>
          )}
          {q.hasNextPage && items.length > 0 && items[items.length - 1].index >= lastIndex - 5 && (
            <button
              onClick={() => q.fetchNextPage()}
              className="w-full py-2 text-center text-xs text-muted-foreground hover:bg-accent"
            >
              {q.isFetchingNextPage ? "Loading…" : "Load more"}
            </button>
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
          </div>
        ) : (
          <div className="p-4 text-sm text-muted-foreground">Not found.</div>
        )}
      </aside>
    </div>
  );
}