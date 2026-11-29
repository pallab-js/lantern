import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { sitemap, type SitemapNode } from "../../lib/api";
import { useUIStore } from "../../lib/store";

interface HostGroup {
  host: string;
  count: number;
  paths: SitemapNode[];
}

export function SitemapFeature() {
  const setActiveSection = useUIStore((s) => s.setActiveSection);
  const setHistoryHost = useUIStore((s) => s.setHistoryHost);
  const q = useQuery({ queryKey: ["sitemap"], queryFn: sitemap });

  const groups = useMemo<HostGroup[]>(() => {
    const map = new Map<string, HostGroup>();
    for (const n of q.data ?? []) {
      let g = map.get(n.host);
      if (!g) {
        g = { host: n.host, count: 0, paths: [] };
        map.set(n.host, g);
      }
      g.count += n.count;
      g.paths.push(n);
    }
    return [...map.values()].sort((a, b) => a.host.localeCompare(b.host));
  }, [q.data]);

  const openHost = (host: string) => {
    setHistoryHost(host);
    setActiveSection("history");
  };

  return (
    <div className="h-full overflow-auto">
      <div className="border-b border-border bg-card px-4 py-3 text-sm font-medium">
        Sitemap
        <span className="ml-2 text-xs font-normal text-muted-foreground">
          {groups.length} hosts · {(q.data ?? []).length} paths
        </span>
      </div>
      {q.isLoading ? (
        <div className="p-4 text-sm text-muted-foreground">Loading…</div>
      ) : groups.length === 0 ? (
        <div className="p-4 text-sm text-muted-foreground">
          No traffic yet. Browse a site through the proxy.
        </div>
      ) : (
        <div className="p-2">
          {groups.map((g) => (
            <div key={g.host} className="mb-1">
              <button type="button"
                onClick={() => openHost(g.host)}
                className="flex w-full items-center gap-2 rounded px-2 py-1 text-left text-sm hover:bg-accent"
              >
                <span className="font-mono">{g.host}</span>
                <span className="ml-auto text-xs text-muted-foreground">{g.count}</span>
              </button>
              <div className="ml-4 border-l border-border pl-2">
                {g.paths.map((p) => (
                  <button type="button"
                    key={p.host + p.path}
                    onClick={() => openHost(g.host)}
                    className="flex w-full items-center gap-2 rounded px-2 py-0.5 text-left text-xs hover:bg-accent"
                  >
                    <span className="truncate font-mono text-muted-foreground">{p.path}</span>
                    <span className="ml-auto shrink-0 text-[10px] text-muted-foreground">
                      {p.methods}
                    </span>
                    <span className="w-8 shrink-0 text-right text-muted-foreground">{p.count}</span>
                  </button>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}