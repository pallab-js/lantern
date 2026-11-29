import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createRule,
  deleteRule,
  listRules,
  setRulesEnabled,
  testRules,
  updateRule,
  type Rule,
} from "../../lib/api";

const TARGETS = [
  ["req_line", "Request line"],
  ["req_header", "Request headers"],
  ["req_body", "Request body"],
  ["resp_status", "Response status"],
  ["resp_header", "Response headers"],
  ["resp_body", "Response body"],
] as const;

export function RulesFeature() {
  const qc = useQueryClient();
  const [enabled, setEnabled] = useState(true);
  const [name, setName] = useState("");
  const [target, setTarget] = useState<string>("req_body");
  const [matcher, setMatcher] = useState("");
  const [replacement, setReplacement] = useState("");
  const [isRegex, setIsRegex] = useState(false);
  const [scopeOnly, setScopeOnly] = useState(false);

  const [testTarget, setTestTarget] = useState("req");
  const [testRaw, setTestRaw] = useState(
    "POST /x HTTP/1.1\r\nHost: a\r\nContent-Length: 11\r\n\r\nhello world",
  );
  const [inScope, setInScope] = useState(true);
  const [testOut, setTestOut] = useState("");
  const [testChanged, setTestChanged] = useState(false);

  const rules = useQuery({ queryKey: ["rules"], queryFn: listRules });
  const items: Rule[] = rules.data ?? [];

  const reload = () => void qc.invalidateQueries({ queryKey: ["rules"] });

  const add = () => {
    if (!matcher) return;
    void createRule({
      id: 0,
      name: name || matcher,
      enabled: true,
      target,
      matcher,
      isRegex,
      replacement,
      scopeOnly,
      ord: items.length,
    } as Rule).then(() => {
      setName("");
      setMatcher("");
      setReplacement("");
      reload();
    });
  };

  const toggle = (r: Rule) => {
    void updateRule({ ...r, enabled: !r.enabled }).then(reload);
  };

  const remove = (id: number) => {
    void deleteRule(id).then(reload);
  };

  const move = (idx: number, dir: -1 | 1) => {
    const next = idx + dir;
    if (next < 0 || next >= items.length) return;
    const a = items[idx];
    const b = items[next];
    void Promise.all([
      updateRule({ ...a, ord: b.ord }),
      updateRule({ ...b, ord: a.ord }),
    ]).then(reload);
  };

  const runTest = () => {
    void testRules(testTarget, new TextEncoder().encode(testRaw), inScope).then((r) => {
      setTestOut(r.result);
      setTestChanged(r.changed);
    });
  };

  return (
    <div className="flex h-full">
      <div className="flex w-80 shrink-0 flex-col border-r border-border bg-card">
        <div className="flex items-center gap-2 border-b border-border px-3 py-2 text-xs">
          <span className="font-medium">Rules</span>
          <label className="ml-auto flex items-center gap-1">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => {
                setEnabled(e.target.checked);
                void setRulesEnabled(e.target.checked);
              }}
            />
            Enabled
          </label>
        </div>

        <div className="border-b border-border p-3 text-xs">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="name"
            className="mb-1 w-full rounded border border-border bg-background px-2 py-1"
          />
          <select
            value={target}
            onChange={(e) => setTarget(e.target.value)}
            className="mb-1 w-full rounded border border-border bg-background px-2 py-1"
          >
            {TARGETS.map(([v, l]) => (
              <option key={v} value={v}>
                {l}
              </option>
            ))}
          </select>
          <input
            value={matcher}
            onChange={(e) => setMatcher(e.target.value)}
            placeholder="match"
            className="mb-1 w-full rounded border border-border bg-background px-2 py-1 font-mono"
          />
          <input
            value={replacement}
            onChange={(e) => setReplacement(e.target.value)}
            placeholder="replace"
            className="mb-1 w-full rounded border border-border bg-background px-2 py-1 font-mono"
          />
          <div className="mb-1 flex gap-3">
            <label className="flex items-center gap-1">
              <input type="checkbox" checked={isRegex} onChange={(e) => setIsRegex(e.target.checked)} />
              regex
            </label>
            <label className="flex items-center gap-1">
              <input type="checkbox" checked={scopeOnly} onChange={(e) => setScopeOnly(e.target.checked)} />
              in-scope only
            </label>
          </div>
          <button type="button"
            onClick={add}
            className="w-full rounded-md bg-primary px-2 py-1 text-primary-foreground"
          >
            Add rule
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-auto">
          {items.length === 0 ? (
            <div className="p-3 text-xs text-muted-foreground">No rules yet.</div>
          ) : (
            items.map((r, i) => (
              <div key={r.id} className="border-b border-border px-3 py-2 text-xs">
                <div className="flex items-center gap-2">
                  <input type="checkbox" checked={r.enabled} onChange={() => toggle(r)} />
                  <span className="truncate font-medium">{r.name}</span>
                  <span className="ml-auto flex gap-1">
                    <button
                      type="button"
                      onClick={() => move(i, -1)}
                      aria-label={`Move rule ${r.name} up`}
                      className="rounded border border-border px-1"
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      onClick={() => move(i, 1)}
                      aria-label={`Move rule ${r.name} down`}
                      className="rounded border border-border px-1"
                    >
                      ↓
                    </button>
                    <button
                      type="button"
                      onClick={() => remove(r.id)}
                      aria-label={`Delete rule ${r.name}`}
                      className="rounded border border-border px-1 text-destructive"
                    >
                      ×
                    </button>
                  </span>
                </div>
                <div className="truncate font-mono text-[11px] text-muted-foreground">
                  {r.target} · {r.isRegex ? "/" : ""}
                  {r.matcher}
                  {r.isRegex ? "/" : ""} → {r.replacement}
                </div>
              </div>
            ))
          )}
        </div>
      </div>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2 text-xs">
          <span className="font-medium">Live tester</span>
          <select
            value={testTarget}
            onChange={(e) => setTestTarget(e.target.value)}
            className="rounded border border-border bg-background px-2 py-0.5"
          >
            <option value="req">request</option>
            <option value="resp">response</option>
          </select>
          <label className="flex items-center gap-1">
            <input type="checkbox" checked={inScope} onChange={(e) => setInScope(e.target.checked)} />
            in scope
          </label>
          <button type="button"
            onClick={runTest}
            className="ml-auto rounded-md bg-primary px-3 py-0.5 text-primary-foreground"
          >
            Test
          </button>
        </div>
        <div className="flex min-h-0 flex-1">
          <textarea
            value={testRaw}
            onChange={(e) => setTestRaw(e.target.value)}
            spellCheck={false}
            className="min-h-0 flex-1 resize-none border-r border-border bg-background p-3 font-mono text-xs focus:outline-none"
          />
          <pre className="min-h-0 flex-1 overflow-auto bg-background p-3 font-mono text-xs">
            {testOut || "Output"}
          </pre>
        </div>
        {testOut && (
          <div className="border-t border-border px-3 py-1 text-[11px] text-muted-foreground">
            {testChanged ? "modified" : "unchanged"}
          </div>
        )}
      </div>
    </div>
  );
}