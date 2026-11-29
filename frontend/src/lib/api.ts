// Thin wrapper over the Wails-generated bindings.
//
// The generated module lives at frontend/bindings (produced by
// `wails3 generate bindings`). When the app runs outside the Wails webview
// (e.g. under Playwright against the Vite dev server) we fall back to mocks so
// UI work does not require the Go side to be running.
import { App } from "../../bindings/github.com/pallab-js/lantern";

export { App };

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