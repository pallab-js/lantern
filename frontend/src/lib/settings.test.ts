import { describe, expect, it } from "vitest";
import {
  DEFAULT_SETTINGS,
  defaultSettings,
  formatBytes,
  normalizeSettings,
  parsePassThrough,
  toProxyConfig,
  validateSettings,
} from "./settings";

describe("settings defaults and normalization", () => {
  it("starts from safe local defaults", () => {
    expect(DEFAULT_SETTINGS).toEqual({
      listenAddr: "127.0.0.1:8080",
      upstream: "",
      passThrough: [],
      maxBodySize: 0,
      autoStartProxy: true,
      retentionDays: 0,
      retentionMaxRows: 0,
      pruneOnStart: false,
      theme: "dark",
    });
  });

  it("returns an independent copy", () => {
    const a = defaultSettings();
    a.passThrough.push("example.com");
    expect(defaultSettings().passThrough).toEqual([]);
  });

  it("fills blanks, clamps negatives and normalizes the theme", () => {
    const got = normalizeSettings({
      listenAddr: "  ",
      upstream: " 127.0.0.1:8888 ",
      passThrough: [" ", "*.example.com", "*.example.com"],
      maxBodySize: -5,
      retentionDays: -1,
      retentionMaxRows: -10,
      autoStartProxy: false,
      pruneOnStart: true,
      theme: "LIGHT",
    });
    expect(got).toEqual({
      listenAddr: "127.0.0.1:8080",
      upstream: "127.0.0.1:8888",
      passThrough: ["*.example.com"],
      maxBodySize: 0,
      autoStartProxy: false,
      retentionDays: 0,
      retentionMaxRows: 0,
      pruneOnStart: true,
      theme: "light",
    });
  });

  it("falls back to dark for an unknown theme and handles malformed input", () => {
    const got = normalizeSettings({
      listenAddr: "127.0.0.1:9000",
      theme: "solarized",
      passThrough: "not-an-array",
      maxBodySize: "big",
      retentionDays: null,
    });
    expect(got.theme).toBe("dark");
    expect(got.passThrough).toEqual([]);
    expect(got.maxBodySize).toBe(0);
    expect(got.retentionDays).toBe(0);
  });
});

describe("settings validation", () => {
  const cases: Array<{
    name: string;
    change: Partial<typeof DEFAULT_SETTINGS>;
    fields: string[];
  }> = [
    { name: "defaults", change: {}, fields: [] },
    { name: "valid custom", change: { listenAddr: "127.0.0.1:9000", upstream: "127.0.0.1:8888" }, fields: [] },
    { name: "listen without port", change: { listenAddr: "127.0.0.1" }, fields: ["listenAddr"] },
    { name: "listen port zero", change: { listenAddr: "127.0.0.1:0" }, fields: ["listenAddr"] },
    { name: "listen port too large", change: { listenAddr: "127.0.0.1:70000" }, fields: ["listenAddr"] },
    { name: "upstream without port", change: { upstream: "proxy.local" }, fields: ["upstream"] },
    { name: "negative body cap", change: { maxBodySize: -1 }, fields: ["maxBodySize"] },
    { name: "negative retention", change: { retentionDays: -1 }, fields: ["retentionDays"] },
    { name: "multiple errors", change: { listenAddr: "bad", retentionMaxRows: -2 }, fields: ["listenAddr", "retentionMaxRows"] },
  ];

  it.each(cases)("$name", ({ change, fields }) => {
    const errors = validateSettings({ ...DEFAULT_SETTINGS, ...change });
    expect(Object.keys(errors).sort()).toEqual([...fields].sort());
  });
});

describe("settings mapping helpers", () => {
  it("maps settings to the proxy config used by StartProxy", () => {
    const s = normalizeSettings({
      listenAddr: "127.0.0.1:9999",
      upstream: "127.0.0.1:8888",
      passThrough: ["*.internal", "localhost"],
      maxBodySize: 4096,
    });
    expect(toProxyConfig(s)).toEqual({
      ListenAddr: "127.0.0.1:9999",
      Upstream: "127.0.0.1:8888",
      PassThrough: ["*.internal", "localhost"],
      MaxBodySize: 4096,
      ProjectPath: "",
    });
  });

  it("parses pass-through globs from lines or commas", () => {
    expect(parsePassThrough("*.example.com\n # a comment\nlocalhost, 127.0.0.1\n\n")).toEqual([
      "*.example.com",
      "localhost",
      "127.0.0.1",
    ]);
  });

  it("formats byte sizes for the storage panel", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1023)).toBe("1023 B");
    expect(formatBytes(1024)).toBe("1.0 KiB");
    expect(formatBytes(1536)).toBe("1.5 KiB");
    expect(formatBytes(1024 * 1024)).toBe("1.0 MiB");
  });
});
