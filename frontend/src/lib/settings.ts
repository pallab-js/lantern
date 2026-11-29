// Pure settings helpers shared by the Settings form, History proxy startup and
// tests. Keeping conversion/validation here means the UI has no duplicate
// knowledge of the backend's ProxyConfig shape.
import type { ProxyConfig } from "../../bindings/github.com/pallab-js/lantern/internal/core/models";

export interface Settings {
  listenAddr: string;
  upstream: string;
  passThrough: string[];
  maxBodySize: number;
  autoStartProxy: boolean;
  retentionDays: number;
  retentionMaxRows: number;
  pruneOnStart: boolean;
  theme: "dark" | "light";
}

export type SettingsErrors = Partial<Record<keyof Settings, string>>;

export const DEFAULT_SETTINGS: Settings = {
  listenAddr: "127.0.0.1:8080",
  upstream: "",
  passThrough: [],
  maxBodySize: 0,
  autoStartProxy: true,
  retentionDays: 0,
  retentionMaxRows: 0,
  pruneOnStart: false,
  theme: "dark",
};

export function defaultSettings(): Settings {
  return { ...DEFAULT_SETTINGS, passThrough: [] };
}

function asRecord(input: unknown): Record<string, unknown> {
  return input !== null && typeof input === "object"
    ? (input as Record<string, unknown>)
    : {};
}

function asString(value: unknown, fallback: string): string {
  return typeof value === "string" ? value.trim() : fallback;
}

function asNumber(value: unknown, fallback: number): number {
  const n = typeof value === "number" ? value : Number(value);
  return Number.isFinite(n) && n >= 0 ? Math.floor(n) : fallback;
}

function asBool(value: unknown, fallback: boolean): boolean {
  return typeof value === "boolean" ? value : fallback;
}

export function normalizeSettings(input: unknown): Settings {
  const raw = asRecord(input);
  const theme = asString(raw.theme, DEFAULT_SETTINGS.theme).toLowerCase();
  const globs = Array.isArray(raw.passThrough)
    ? (raw.passThrough as unknown[]).filter((v): v is string => typeof v === "string")
    : [];
  return {
    listenAddr: asString(raw.listenAddr, DEFAULT_SETTINGS.listenAddr) || DEFAULT_SETTINGS.listenAddr,
    upstream: asString(raw.upstream, ""),
    passThrough: [...new Set(globs.map((g) => g.trim()).filter(Boolean))],
    maxBodySize: asNumber(raw.maxBodySize, 0),
    autoStartProxy: asBool(raw.autoStartProxy, DEFAULT_SETTINGS.autoStartProxy),
    retentionDays: asNumber(raw.retentionDays, 0),
    retentionMaxRows: asNumber(raw.retentionMaxRows, 0),
    pruneOnStart: asBool(raw.pruneOnStart, false),
    theme: theme === "light" ? "light" : "dark",
  };
}

function validHostPort(value: string): boolean {
  const match = /^(\[[^\]]+\]|[^:\s]+):(\d+)$/.exec(value);
  if (!match) return false;
  const port = Number(match[2]);
  return port >= 1 && port <= 65535;
}

export function validateSettings(s: Settings): SettingsErrors {
  const errors: SettingsErrors = {};
  if (!validHostPort(s.listenAddr)) {
    errors.listenAddr = "Use a host:port, e.g. 127.0.0.1:8080";
  }
  if (s.upstream && !validHostPort(s.upstream)) {
    errors.upstream = "Use a host:port, e.g. 127.0.0.1:8888";
  }
  if (s.maxBodySize < 0) errors.maxBodySize = "Must be zero or positive";
  if (s.retentionDays < 0) errors.retentionDays = "Must be zero or positive";
  if (s.retentionMaxRows < 0) errors.retentionMaxRows = "Must be zero or positive";
  return errors;
}

export function toProxyConfig(s: Settings): ProxyConfig {
  return {
    ListenAddr: s.listenAddr,
    Upstream: s.upstream,
    PassThrough: [...s.passThrough],
    MaxBodySize: s.maxBodySize,
    ProjectPath: "",
  };
}

export function parsePassThrough(text: string): string[] {
  return [...new Set(
    text
      .split(/[\n,]/)
      .map((line) => line.trim())
      .filter((line) => line && !line.startsWith("#")),
  )];
}

export function formatPassThrough(globs: string[]): string {
  return globs.join("\n");
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KiB", "MiB", "GiB", "TiB"];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
}
