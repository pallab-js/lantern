import { useEffect, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { useUIStore, type SectionId } from "./lib/store";
import { installHotkeyListener } from "./lib/hotkeys";
import { getSettings, ping, proxyStatus, version } from "./lib/api";
import { normalizeSettings } from "./lib/settings";
import { HistoryFeature } from "./features/history";
import { InterceptFeature } from "./features/intercept";
import { ReplayFeature } from "./features/replay";
import { AutomateFeature } from "./features/automate";
import { SitemapFeature } from "./features/sitemap";
import { FindingsFeature } from "./features/findings";
import { RulesFeature } from "./features/rules";
import { ScopeFeature } from "./features/scope";
import { ConvertFeature } from "./features/convert";
import { SettingsFeature } from "./features/settings";

interface NavItem {
  id: SectionId;
  label: string;
  hint: string;
}

const NAV: NavItem[] = [
  { id: "history", label: "History", hint: "HTTP history" },
  { id: "intercept", label: "Intercept", hint: "Hold & edit" },
  { id: "replay", label: "Replay", hint: "Resend requests" },
  { id: "automate", label: "Automate", hint: "Fuzz" },
  { id: "sitemap", label: "Sitemap", hint: "Hosts & paths" },
  { id: "findings", label: "Findings", hint: "Report" },
  { id: "rules", label: "Rules", hint: "Match & replace" },
  { id: "scope", label: "Scope", hint: "Allow/deny hosts" },
  { id: "convert", label: "Convert", hint: "Workflows" },
  { id: "settings", label: "Settings", hint: "Preferences" },
];

const FEATURES: Record<SectionId, () => JSX.Element> = {
  history: HistoryFeature,
  intercept: InterceptFeature,
  replay: ReplayFeature,
  automate: AutomateFeature,
  sitemap: SitemapFeature,
  findings: FindingsFeature,
  rules: RulesFeature,
  scope: ScopeFeature,
  convert: ConvertFeature,
  settings: SettingsFeature,
};

export default function App() {
  const activeSection = useUIStore((s) => s.activeSection);
  const setActiveSection = useUIStore((s) => s.setActiveSection);
  const setTheme = useUIStore((s) => s.setTheme);
  const theme = useUIStore((s) => s.theme);
  const ver = useQuery({ queryKey: ["version"], queryFn: version });
  const proxy = useQuery({ queryKey: ["proxyStatus"], queryFn: proxyStatus });
  const settings = useQuery({ queryKey: ["settings"], queryFn: getSettings });
  const pong = useQuery({ queryKey: ["ping"], queryFn: ping, enabled: false });
  const appliedTheme = useRef<string | null>(null);

  useEffect(() => installHotkeyListener(), []);
  useEffect(() => {
    if (!settings.data) return;
    const savedTheme = normalizeSettings(settings.data).theme;
    if (appliedTheme.current === savedTheme) return;
    appliedTheme.current = savedTheme;
    setTheme(savedTheme);
  }, [settings.data, setTheme]);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);

  const Active = FEATURES[activeSection] ?? HistoryFeature;

  return (
    <div className="flex h-full w-full overflow-hidden">
      <nav aria-label="Primary" className="flex w-52 shrink-0 flex-col gap-1 border-r border-border bg-card p-2">
        <div className="flex items-center gap-2 px-2 py-3">
          <div className="flex h-7 w-7 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground">
            L
          </div>
          <span className="text-sm font-semibold tracking-tight">Lantern</span>
        </div>
        <div className="mt-1 flex flex-col gap-0.5">
          {NAV.map((item) => (
            <button type="button"
              key={item.id}
              onClick={() => setActiveSection(item.id)}
              title={item.hint}
              aria-current={activeSection === item.id ? "page" : undefined}
              className={
                "flex items-center rounded-md px-3 py-2 text-left text-sm transition-colors " +
                (activeSection === item.id
                  ? "bg-accent text-accent-foreground"
                  : "text-muted-foreground hover:bg-accent hover:text-accent-foreground")
              }
            >
              {item.label}
            </button>
          ))}
        </div>
        <div className="mt-auto px-2 py-2">
          <button type="button"
            onClick={() => pong.refetch()}
            className="w-full rounded-md border border-border px-3 py-2 text-left text-xs text-muted-foreground hover:bg-accent"
          >
            {pong.isFetching
              ? "Pinging…"
              : pong.data
                ? `Ping: ${pong.data}`
                : "Test Go binding (Ping)"}
          </button>
        </div>
      </nav>

      <main className="min-w-0 flex-1 pb-8">
        <Active />
      </main>

      <footer className="pointer-events-none absolute bottom-0 left-52 right-0 flex h-8 items-center justify-between border-t border-border bg-card px-3 text-xs text-muted-foreground">
        <span className="pointer-events-auto flex items-center gap-2">
          <span
            className={
              "inline-block h-2 w-2 rounded-full " +
              (proxy.data?.running ? "bg-success" : "bg-destructive")
            }
          />
          {proxy.data?.running ? "proxy up" : "proxy down"}
          <span aria-hidden="true" className="text-border">|</span>
          {proxy.data?.addr || settings.data?.listenAddr || "127.0.0.1:8080"}
        </span>
        <span className="pointer-events-auto">
          core {ver.data ?? "…"}
        </span>
      </footer>
    </div>
  );
}