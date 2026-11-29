// Thin wrapper over the Wails-generated bindings.
//
// The generated module lives at frontend/bindings (produced by
// `wails3 generate bindings`). When the app runs outside the Wails webview
// (e.g. under Playwright against the Vite dev server) we fall back to mocks so
// UI work does not require the Go side to be running.
import { App } from "../../bindings/github.com/pallab-js/lantern";
import type {
  ProxyConfig,
  ProxyStatus,
} from "../../bindings/github.com/pallab-js/lantern/internal/core/models";
import type {
  Exchange,
  ExchangeMeta,
} from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type { Preset } from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type { Session, Collection } from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type { Rule, ScopeRule } from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type { Finding, SitemapNode } from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type {
  AutomateResult,
  AutomateSession,
  WSMessage,
} from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type {
  Config as AutomateConfig,
} from "../../bindings/github.com/pallab-js/lantern/internal/core/automate/models";
import type {
  Result as WorkflowResult,
} from "../../bindings/github.com/pallab-js/lantern/internal/core/workflow/models";
import type { Workflow } from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import type { Result as ReplayResult } from "../../bindings/github.com/pallab-js/lantern/internal/core/replay/models";
import type {
  View as InterceptView,
  InterceptEvent,
} from "../../bindings/github.com/pallab-js/lantern/internal/core/intercept/models";
import type { StorageInfo } from "../../bindings/github.com/pallab-js/lantern/internal/core/store/models";
import {
  defaultSettings,
  normalizeSettings,
  toProxyConfig,
  type Settings,
} from "./settings";

export { App };
export type { ProxyConfig, ProxyStatus, Exchange, ExchangeMeta, Preset, InterceptView, InterceptEvent };
export type { Session, Collection, ReplayResult, Rule, ScopeRule, Finding, SitemapNode };
export type { AutomateConfig, AutomateResult, AutomateSession, WSMessage };
export type { WorkflowResult, Workflow, Settings, StorageInfo };
export interface AutomateProgress {
  taskId: number;
  done: number;
  total: number;
}

export const isDesktop =
  typeof window !== "undefined" && !!(window as unknown as { wails?: unknown }).wails;

export async function ping(): Promise<string> {
  if (!isDesktop) return "pong (mock)";
  return App.Ping();
}

export async function version(): Promise<string> {
  if (!isDesktop) return "0.1.0-mock";
  return App.Version();
}

export async function startProxy(cfg: ProxyConfig): Promise<void> {
  if (!isDesktop) return;
  return App.StartProxy(cfg);
}

export async function stopProxy(): Promise<void> {
  if (!isDesktop) return;
  return App.StopProxy();
}

export async function proxyStatus(): Promise<ProxyStatus> {
  if (!isDesktop) return { running: false, addr: "" } as ProxyStatus;
  return App.ProxyStatus();
}

export async function history(
  cursor: number,
  limit: number,
  host = "",
): Promise<ExchangeMeta[]> {
  if (!isDesktop) return [];
  return App.History(cursor, limit, host);
}

export async function getExchange(id: number): Promise<Exchange | null> {
  if (!isDesktop) return null;
  return App.GetExchange(id);
}

export async function search(
  query: string,
  cursor: number,
  limit: number,
): Promise<ExchangeMeta[]> {
  if (!isDesktop) return [];
  return App.Search(query, cursor, limit);
}

export async function listPresets(): Promise<Preset[]> {
  if (!isDesktop) return [];
  return App.ListPresets();
}

export async function savePreset(
  name: string,
  alias: string,
  expr: string,
): Promise<number> {
  if (!isDesktop) return -1;
  return App.SavePreset(name, alias, expr);
}

export async function deletePreset(id: number): Promise<void> {
  if (!isDesktop) return;
  return App.DeletePreset(id);
}

export async function interceptList(): Promise<InterceptView[]> {
  if (!isDesktop) return [];
  return App.InterceptList();
}

export async function interceptForward(id: number, raw: Uint8Array): Promise<boolean> {
  if (!isDesktop) return false;
  return App.InterceptForward(id, raw);
}

export async function interceptDrop(id: number): Promise<boolean> {
  if (!isDesktop) return false;
  return App.InterceptDrop(id);
}

export async function interceptForwardAll(): Promise<void> {
  if (!isDesktop) return;
  return App.InterceptForwardAll();
}

export async function interceptSetEnabled(req: boolean, resp: boolean): Promise<void> {
  if (!isDesktop) return;
  return App.InterceptSetEnabled(req, resp);
}

export async function replaySend(
  host: string,
  port: string,
  tls: boolean,
  raw: Uint8Array,
  autoCL: boolean,
  sessionID: number,
): Promise<ReplayResult | null> {
  if (!isDesktop) return null;
  return App.ReplaySend(host, port, tls, raw, autoCL, sessionID);
}

export async function listSessions(): Promise<Session[]> {
  if (!isDesktop) return [];
  return App.ListSessions();
}

export async function createSession(se: Session): Promise<number> {
  if (!isDesktop) return -1;
  return App.CreateSession(se);
}

export async function saveDraft(id: number, draft: Uint8Array): Promise<void> {
  if (!isDesktop) return;
  return App.SaveDraft(id, draft);
}

export async function listEntries(sessionID: number): Promise<number[]> {
  if (!isDesktop) return [];
  return App.ListEntries(sessionID);
}

export async function listCollections(): Promise<Collection[]> {
  if (!isDesktop) return [];
  return App.ListCollections();
}

export async function createCollection(name: string): Promise<number> {
  if (!isDesktop) return -1;
  return App.CreateCollection(name);
}

export async function listRules(): Promise<Rule[]> {
  if (!isDesktop) return [];
  return App.ListRules();
}

export async function createRule(r: Rule): Promise<number> {
  if (!isDesktop) return -1;
  return App.CreateRule(r);
}

export async function updateRule(r: Rule): Promise<void> {
  if (!isDesktop) return;
  return App.UpdateRule(r);
}

export async function deleteRule(id: number): Promise<void> {
  if (!isDesktop) return;
  return App.DeleteRule(id);
}

export async function setRulesEnabled(on: boolean): Promise<void> {
  if (!isDesktop) return;
  return App.SetRulesEnabled(on);
}

export async function listScope(): Promise<ScopeRule[]> {
  if (!isDesktop) return [];
  return App.ListScope();
}

export async function createScope(kind: string, pattern: string): Promise<number> {
  if (!isDesktop) return -1;
  return App.CreateScope(kind, pattern);
}

export async function deleteScope(id: number): Promise<void> {
  if (!isDesktop) return;
  return App.DeleteScope(id);
}

export async function setScopeEnabled(on: boolean): Promise<void> {
  if (!isDesktop) return;
  return App.SetScopeEnabled(on);
}

export async function testRules(
  target: string,
  raw: Uint8Array,
  inScope: boolean,
): Promise<{ result: string; changed: boolean }> {
  if (!isDesktop) return { result: "", changed: false };
  const [result, changed] = await App.TestRules(target, raw, inScope);
  return { result, changed };
}

export async function sitemap(): Promise<SitemapNode[]> {
  if (!isDesktop) return [];
  return App.Sitemap();
}

export async function listFindings(): Promise<Finding[]> {
  if (!isDesktop) return [];
  return App.ListFindings();
}

export async function createFinding(f: Finding): Promise<number> {
  if (!isDesktop) return -1;
  return App.CreateFinding(f);
}

export async function updateFinding(f: Finding): Promise<void> {
  if (!isDesktop) return;
  return App.UpdateFinding(f);
}

export async function deleteFinding(id: number): Promise<void> {
  if (!isDesktop) return;
  return App.DeleteFinding(id);
}

export async function exportTraffic(kind: string, ids: number[]): Promise<string> {
  if (!isDesktop) return "";
  return App.Export(kind, ids);
}

export async function automateStart(cfg: AutomateConfig): Promise<number> {
  if (!isDesktop) return -1;
  return App.AutomateStart(cfg);
}

export async function automatePause(taskID: number): Promise<void> {
  if (!isDesktop) return;
  return App.AutomatePause(taskID);
}

export async function automateResume(taskID: number): Promise<void> {
  if (!isDesktop) return;
  return App.AutomateResume(taskID);
}

export async function automateCancel(taskID: number): Promise<void> {
  if (!isDesktop) return;
  return App.AutomateCancel(taskID);
}

export async function listAutomateSessions(): Promise<AutomateSession[]> {
  if (!isDesktop) return [];
  return App.ListAutomateSessions();
}

export async function createAutomateSession(s: AutomateSession): Promise<number> {
  if (!isDesktop) return -1;
  return App.CreateAutomateSession(s);
}

export async function listAutomateResults(taskID: number): Promise<AutomateResult[]> {
  if (!isDesktop) return [];
  return App.ListAutomateResults(taskID);
}

export async function listWSMessages(requestID: number): Promise<WSMessage[]> {
  if (!isDesktop) return [];
  return App.ListWSMessages(requestID);
}

export async function replayWSFrame(requestID: number, messageID: number): Promise<void> {
  if (!isDesktop) return;
  return App.ReplayWSFrame(requestID, messageID);
}

export async function runWorkflow(graphJSON: string, input: string): Promise<WorkflowResult | null> {
  if (!isDesktop) return null;
  return App.RunWorkflow(graphJSON, input);
}

export async function listWorkflows(): Promise<Workflow[]> {
  if (!isDesktop) return [];
  return App.ListWorkflows();
}

export async function saveWorkflow(w: Workflow): Promise<number> {
  if (!isDesktop) return -1;
  return App.SaveWorkflow(w);
}

export async function updateWorkflow(w: Workflow): Promise<void> {
  if (!isDesktop) return;
  return App.UpdateWorkflow(w);
}

export async function deleteWorkflow(id: number): Promise<void> {
  if (!isDesktop) return;
  return App.DeleteWorkflow(id);
}

export async function getSettings(): Promise<Settings> {
  if (!isDesktop) return defaultSettings();
  return normalizeSettings(await App.GetSettings());
}

export async function saveSettings(s: Settings): Promise<void> {
  if (!isDesktop) return;
  return App.SaveSettings(s);
}

export async function loadProxyConfig(): Promise<ProxyConfig> {
  if (!isDesktop) return toProxyConfig(defaultSettings());
  return App.ProxyConfig();
}

export async function dataDir(): Promise<string> {
  if (!isDesktop) return "";
  return App.DataDir();
}

export async function caCertPEM(): Promise<string> {
  if (!isDesktop) {
    return "-----BEGIN CERTIFICATE-----\nMOCK LANTERN CA\n-----END CERTIFICATE-----\n";
  }
  return App.CACertPEM();
}

export async function storageInfo(): Promise<StorageInfo> {
  if (!isDesktop) return { path: "", sizeBytes: 0, requests: 0 };
  return App.StorageInfo();
}

export async function pruneHistory(): Promise<number> {
  if (!isDesktop) return 0;
  return App.PruneHistory();
}

export async function vacuum(): Promise<void> {
  if (!isDesktop) return;
  return App.Vacuum();
}