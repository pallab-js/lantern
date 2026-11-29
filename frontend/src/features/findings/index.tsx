import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createFinding,
  deleteFinding,
  listFindings,
  updateFinding,
  type Finding,
} from "../../lib/api";

const SEVERITIES = ["info", "low", "medium", "high", "critical"];

function sevColor(s: string): string {
  switch (s) {
    case "critical":
    case "high":
      return "bg-destructive/20 text-destructive";
    case "medium":
      return "bg-warning/20 text-warning";
    case "low":
      return "bg-info/20 text-info";
    default:
      return "bg-muted text-muted-foreground";
  }
}

export function FindingsFeature() {
  const qc = useQueryClient();
  const [requestId, setRequestId] = useState("");
  const [title, setTitle] = useState("");
  const [severity, setSeverity] = useState("medium");
  const [description, setDescription] = useState("");
  const [reporter, setReporter] = useState("");

  const findings = useQuery({ queryKey: ["findings"], queryFn: listFindings });
  const items: Finding[] = findings.data ?? [];
  const reload = () => void qc.invalidateQueries({ queryKey: ["findings"] });

  const add = () => {
    if (!title) return;
    void createFinding({
      id: 0,
      requestId: Number(requestId) || 0,
      title,
      description,
      severity,
      reporter,
      createdMs: Date.now(),
    } as Finding).then(() => {
      setTitle("");
      setDescription("");
      setRequestId("");
      reload();
    });
  };

  const remove = (id: number) => void deleteFinding(id).then(reload);

  const cycleSeverity = (f: Finding) => {
    const i = SEVERITIES.indexOf(f.severity);
    const next = SEVERITIES[(i + 1) % SEVERITIES.length];
    void updateFinding({ ...f, severity: next }).then(reload);
  };

  return (
    <div className="flex h-full">
      <div className="flex w-80 shrink-0 flex-col border-r border-border bg-card">
        <div className="border-b border-border px-3 py-2 text-sm font-medium">New finding</div>
        <div className="space-y-1 p-3 text-xs">
          <input
            value={requestId}
            onChange={(e) => setRequestId(e.target.value)}
            placeholder="request id (optional)"
            className="w-full rounded border border-border bg-background px-2 py-1 font-mono"
          />
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="title"
            className="w-full rounded border border-border bg-background px-2 py-1"
          />
          <select
            value={severity}
            onChange={(e) => setSeverity(e.target.value)}
            className="w-full rounded border border-border bg-background px-2 py-1"
          >
            {SEVERITIES.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
          <textarea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="description"
            className="h-24 w-full resize-none rounded border border-border bg-background px-2 py-1"
          />
          <input
            value={reporter}
            onChange={(e) => setReporter(e.target.value)}
            placeholder="reporter"
            className="w-full rounded border border-border bg-background px-2 py-1"
          />
          <button type="button"
            onClick={add}
            className="w-full rounded-md bg-primary px-2 py-1 text-primary-foreground"
          >
            Add finding
          </button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-auto">
        <div className="border-b border-border bg-card px-3 py-2 text-sm font-medium">
          Findings
          <span className="ml-2 text-xs font-normal text-muted-foreground">{items.length}</span>
        </div>
        {items.length === 0 ? (
          <div className="p-4 text-sm text-muted-foreground">No findings yet.</div>
        ) : (
          items.map((f) => (
            <div key={f.id} className="border-b border-border px-3 py-2 text-xs">
              <div className="flex items-center gap-2">
                <button type="button"
                  onClick={() => cycleSeverity(f)}
                  className={"rounded px-1 text-[10px] uppercase " + sevColor(f.severity)}
                  title="click to change severity"
                >
                  {f.severity}
                </button>
                <span className="font-medium">{f.title}</span>
                {f.requestId > 0 && (
                  <span className="text-muted-foreground">#{f.requestId}</span>
                )}
                <button type="button"
                  onClick={() => remove(f.id)}
                  aria-label={`Delete finding ${f.title}`}
                  className="ml-auto rounded border border-border px-1 text-destructive"
                >
                  ×
                </button>
              </div>
              {f.description && (
                <div className="mt-0.5 whitespace-pre-wrap text-muted-foreground">
                  {f.description}
                </div>
              )}
              {f.reporter && (
                <div className="mt-0.5 text-[10px] text-muted-foreground">by {f.reporter}</div>
              )}
            </div>
          ))
        )}
      </div>
    </div>
  );
}