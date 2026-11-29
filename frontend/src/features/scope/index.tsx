import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createScope,
  deleteScope,
  listScope,
  setScopeEnabled,
  type ScopeRule,
} from "../../lib/api";

export function ScopeFeature() {
  const qc = useQueryClient();
  const [enabled, setEnabled] = useState(true);
  const [kind, setKind] = useState("allow");
  const [pattern, setPattern] = useState("");

  const scope = useQuery({ queryKey: ["scope"], queryFn: listScope });
  const items: ScopeRule[] = scope.data ?? [];
  const reload = () => void qc.invalidateQueries({ queryKey: ["scope"] });

  const add = () => {
    if (!pattern) return;
    void createScope(kind, pattern).then(() => {
      setPattern("");
      reload();
    });
  };

  return (
    <div className="mx-auto flex h-full w-full max-w-2xl flex-col">
      <div className="flex items-center gap-2 border-b border-border bg-card px-4 py-3 text-sm">
        <span className="font-medium">Scope</span>
        <label className="ml-auto flex items-center gap-1 text-xs">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => {
              setEnabled(e.target.checked);
              void setScopeEnabled(e.target.checked);
            }}
          />
          Enabled
        </label>
      </div>

      <div className="flex gap-2 border-b border-border p-4 text-xs">
        <select
          value={kind}
          onChange={(e) => setKind(e.target.value)}
          className="rounded border border-border bg-background px-2 py-1"
        >
          <option value="allow">allow</option>
          <option value="deny">deny</option>
        </select>
        <input
          value={pattern}
          onChange={(e) => setPattern(e.target.value)}
          placeholder="*.example.com"
          className="flex-1 rounded border border-border bg-background px-2 py-1 font-mono"
        />
        <button type="button"
          onClick={add}
          className="rounded-md bg-primary px-3 py-1 text-primary-foreground"
        >
          Add
        </button>
      </div>

      <div className="min-h-0 flex-1 overflow-auto">
        {items.length === 0 ? (
          <div className="p-4 text-xs text-muted-foreground">
            No scope rules. Everything is in scope.
          </div>
        ) : (
          items.map((r) => (
            <div
              key={r.id}
              className="flex items-center gap-2 border-b border-border px-4 py-2 text-xs"
            >
              <span
                className={
                  "rounded px-1 text-[10px] uppercase " +
                  (r.kind === "deny"
                    ? "bg-destructive/20 text-destructive"
                    : "bg-success/20 text-success")
                }
              >
                {r.kind}
              </span>
              <span className="font-mono">{r.pattern}</span>
              <button type="button"
                onClick={() => void deleteScope(r.id).then(reload)}
                aria-label={`Delete scope rule ${r.pattern}`}
                className="ml-auto rounded border border-border px-1 text-destructive"
              >
                ×
              </button>
            </div>
          ))
        )}
      </div>
    </div>
  );
}