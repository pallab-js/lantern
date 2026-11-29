import { useMemo, useState } from "react";
import {
  ReactFlow,
  Background,
  Controls,
  addEdge,
  useEdgesState,
  useNodesState,
  type Connection,
  type Edge,
  type Node,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  deleteWorkflow,
  listWorkflows,
  runWorkflow,
  saveWorkflow,
  type WorkflowResult,
} from "../../lib/api";

type NodeData = { label: string; ntype: string; value: string; replacement: string };
type FlowNode = Node<NodeData>;

const PALETTE: [string, string][] = [
  ["input", "Input"],
  ["base64", "Base64"],
  ["url", "URL"],
  ["hex", "Hex"],
  ["hash", "Hash"],
  ["jsonpath", "JSON path"],
  ["regex", "Regex"],
  ["js", "JavaScript"],
  ["ifelse", "If/Else"],
  ["output", "Output"],
];

let seq = 0;
const nid = () => `n${++seq}`;

export function ConvertFeature() {
  const qc = useQueryClient();
  const [nodes, setNodes, onNodesChange] = useNodesState<FlowNode>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [input, setInput] = useState("hello");
  const [result, setResult] = useState<WorkflowResult | null>(null);
  const [name, setName] = useState("");
  const [passive, setPassive] = useState(false);
  const workflows = useQuery({ queryKey: ["workflows"], queryFn: listWorkflows });

  const graph = useMemo(
    () => ({
      nodes: nodes.map((n) => ({
        id: n.id,
        type: n.data.ntype,
        value: n.data.value,
        replacement: n.data.replacement,
      })),
      edges: edges.map((e) => ({ from: e.source, to: e.target, branch: "" })),
    }),
    [nodes, edges],
  );

  const addNode = (ntype: string, label: string) => {
    const id = nid();
    setNodes((ns) => [
      ...ns,
      {
        id,
        type: "default",
        position: { x: 40 + Math.random() * 200, y: 40 + Math.random() * 200 },
        data: { label, ntype, value: "", replacement: "" },
      },
    ]);
  };

  const onConnect = (c: Connection) => setEdges((es) => addEdge(c, es));

  const patch = (id: string, p: Partial<NodeData>) =>
    setNodes((ns) => ns.map((n) => (n.id === id ? { ...n, data: { ...n.data, ...p } } : n)));

  const run = () => {
    void runWorkflow(JSON.stringify(graph), input).then(setResult);
  };

  const save = () => {
    void saveWorkflow({
      id: 0,
      name: name || `workflow-${Date.now()}`,
      graph: JSON.stringify(graph),
      enabled: true,
      passive,
    } as never).then(() => qc.invalidateQueries({ queryKey: ["workflows"] }));
  };

  const load = (id: number) => {
    const w = workflows.data?.find((x) => x.id === id);
    if (!w) return;
    try {
      const g = JSON.parse(w.graph) as {
        nodes: { id: string; type: string; value: string; replacement: string }[];
        edges: { from: string; to: string }[];
      };
      setNodes(
        g.nodes.map((n, i) => ({
          id: n.id,
          type: "default",
          position: { x: 40 + (i % 4) * 180, y: 40 + Math.floor(i / 4) * 120 },
          data: { label: n.type, ntype: n.type, value: n.value, replacement: n.replacement },
        })),
      );
      setEdges(g.edges.map((e) => ({ id: `${e.from}-${e.to}`, source: e.from, target: e.to })));
      setName(w.name);
      setPassive(w.passive);
    } catch {
      /* ignore malformed graph */
    }
  };

  const sel = nodes.find((n) => n.id === selected);

  return (
    <div className="flex h-full">
      <div className="flex w-56 shrink-0 flex-col border-r border-border bg-card">
        <div className="border-b border-border px-3 py-2 text-sm font-medium">Nodes</div>
        <div className="grid grid-cols-2 gap-1 p-2">
          {PALETTE.map(([t, l]) => (
            <button type="button"
              key={t}
              onClick={() => addNode(t, l)}
              className="rounded border border-border px-2 py-1 text-left text-xs hover:bg-accent"
            >
              {l}
            </button>
          ))}
        </div>
        <div className="border-t border-border p-2 text-xs">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="workflow name"
            className="mb-1 w-full rounded border border-border bg-background px-2 py-1"
          />
          <label className="mb-1 flex items-center gap-1">
            <input type="checkbox" checked={passive} onChange={(e) => setPassive(e.target.checked)} />
            passive (tag traffic)
          </label>
          <button type="button"
            onClick={save}
            className="w-full rounded-md bg-primary px-2 py-1 text-primary-foreground"
          >
            Save
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-auto border-t border-border">
          {(workflows.data ?? []).map((w) => (
            <div key={w.id} className="flex items-center gap-1 border-b border-border px-2 py-1 text-xs">
              <button type="button" onClick={() => load(w.id)} className="truncate text-left hover:underline">
                {w.name}
                {w.passive ? " · passive" : ""}
              </button>
              <button type="button"
                onClick={() => void deleteWorkflow(w.id).then(() => qc.invalidateQueries({ queryKey: ["workflows"] }))}
                aria-label={`Delete workflow ${w.name}`}
                className="ml-auto text-destructive"
              >
                ×
              </button>
            </div>
          ))}
        </div>
      </div>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-center gap-2 border-b border-border bg-card px-3 py-2 text-xs">
          <input
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder="input"
            className="w-48 rounded border border-border bg-background px-2 py-0.5 font-mono"
          />
          <button type="button"
            onClick={run}
            className="rounded-md bg-primary px-3 py-0.5 text-primary-foreground"
          >
            Run
          </button>
          {sel && (
            <div className="ml-2 flex items-center gap-1">
              <span className="text-muted-foreground">{sel.data.label}</span>
              <input
                value={sel.data.value}
                onChange={(e) => patch(sel.id, { value: e.target.value })}
                placeholder="value"
                className="w-40 rounded border border-border bg-background px-2 py-0.5 font-mono"
              />
              {sel.data.ntype === "regex" && (
                <input
                  value={sel.data.replacement}
                  onChange={(e) => patch(sel.id, { replacement: e.target.value })}
                  placeholder="replace"
                  className="w-32 rounded border border-border bg-background px-2 py-0.5 font-mono"
                />
              )}
            </div>
          )}
        </div>
        <div className="min-h-0 flex-1">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            onNodesChange={onNodesChange}
            onEdgesChange={onEdgesChange}
            onConnect={onConnect}
            onNodeClick={(_, n) => setSelected(n.id)}
            fitView
          >
            <Background />
            <Controls />
          </ReactFlow>
        </div>
        {result && (
          <div className="max-h-40 overflow-auto border-t border-border bg-card p-2 font-mono text-[11px]">
            <div className="mb-1 text-muted-foreground">output</div>
            <pre className="whitespace-pre-wrap break-all">{result.output}</pre>
          </div>
        )}
      </div>
    </div>
  );
}