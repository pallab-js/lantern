import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";
import {
  interceptList,
  interceptForward,
  interceptDrop,
  interceptForwardAll,
  interceptSetEnabled,
  isDesktop,
  type InterceptView,
} from "../../lib/api";

function decode(raw: number[] | undefined): string {
  if (!raw || raw.length === 0) return "";
  return new TextDecoder().decode(Uint8Array.from(raw));
}

export function InterceptFeature() {
  const qc = useQueryClient();
  const [selected, setSelected] = useState<number | null>(null);
  const [draft, setDraft] = useState("");
  const [reqOn, setReqOn] = useState(false);
  const [respOn, setRespOn] = useState(false);

  const queue = useQuery({ queryKey: ["intercept"], queryFn: interceptList });

  useEffect(() => {
    if (!isDesktop) return;
    const off = Events.On("intercept", () => {
      void qc.invalidateQueries({ queryKey: ["intercept"] });
    });
    return () => off();
  }, [qc]);

  useEffect(() => {
    if (selected != null) {
      const item = queue.data?.find((i) => i.id === selected);
      if (item) setDraft(decode(item.raw));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected, queue.data]);

  const items: InterceptView[] = queue.data ?? [];

  const toggleReq = (v: boolean) => {
    setReqOn(v);
    void interceptSetEnabled(v, respOn);
  };
  const toggleResp = (v: boolean) => {
    setRespOn(v);
    void interceptSetEnabled(reqOn, v);
  };

  const forward = (id: number) => {
    const bytes = new TextEncoder().encode(draft);
    void interceptForward(id, bytes).then(() => {
      setSelected(null);
      void qc.invalidateQueries({ queryKey: ["intercept"] });
    });
  };
  const drop = (id: number) => {
    void interceptDrop(id).then(() => {
      setSelected(null);
      void qc.invalidateQueries({ queryKey: ["intercept"] });
    });
  };

  return (
    <div className="flex h-full">
      <div className="flex w-72 shrink-0 flex-col border-r border-border bg-card">
        <div className="flex items-center gap-3 border-b border-border px-3 py-2 text-xs">
          <label className="flex items-center gap-1">
            <input type="checkbox" checked={reqOn} onChange={(e) => toggleReq(e.target.checked)} />
            Requests
          </label>
          <label className="flex items-center gap-1">
            <input type="checkbox" checked={respOn} onChange={(e) => toggleResp(e.target.checked)} />
            Responses
          </label>
          <button type="button"
            onClick={() => {
              void interceptForwardAll();
            }}
            className="ml-auto rounded border border-border px-2 py-0.5 hover:bg-accent"
          >
            Forward all
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {items.length === 0 ? (
            <div className="p-3 text-xs text-muted-foreground">
              Queue empty. Enable interception and browse.
            </div>
          ) : (
            items.map((it) => (
              <button type="button"
                key={it.id}
                onClick={() => setSelected(it.id)}
                className={
                  "block w-full border-b border-border px-3 py-2 text-left text-xs hover:bg-accent " +
                  (selected === it.id ? "bg-accent" : "")
                }
              >
                <div className="flex items-center gap-2">
                  <span className="rounded bg-muted px-1 text-[10px] uppercase text-muted-foreground">
                    {it.stage === 0 ? "req" : "resp"}
                  </span>
                  <span className="font-mono">{it.meta.method}</span>
                  <span className="ml-auto text-muted-foreground">{it.meta.code || ""}</span>
                </div>
                <div className="truncate text-muted-foreground">
                  {it.meta.host}
                  {it.meta.path}
                </div>
              </button>
            ))
          )}
        </div>
      </div>

      <div className="flex min-w-0 flex-1 flex-col">
        {selected == null ? (
          <div className="p-4 text-sm text-muted-foreground">
            Select a queued exchange to edit and forward or drop it.
          </div>
        ) : (
          <>
            <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2">
              <button type="button"
                onClick={() => forward(selected)}
                className="rounded-md bg-success/20 px-3 py-1 text-xs text-success"
              >
                Forward
              </button>
              <button type="button"
                onClick={() => drop(selected)}
                className="rounded-md bg-destructive/20 px-3 py-1 text-xs text-destructive"
              >
                Drop
              </button>
            </div>
            <textarea
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              spellCheck={false}
              className="min-h-0 flex-1 resize-none bg-background p-3 font-mono text-xs text-foreground focus:outline-none"
            />
          </>
        )}
      </div>
    </div>
  );
}