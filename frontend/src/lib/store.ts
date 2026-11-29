import { create } from "zustand";

export type SectionId =
  | "history"
  | "intercept"
  | "replay"
  | "automate"
  | "sitemap"
  | "findings"
  | "rules"
  | "scope"
  | "convert"
  | "settings";

interface UIState {
  activeSection: SectionId;
  setActiveSection: (section: SectionId) => void;
  historyHost: string;
  setHistoryHost: (host: string) => void;
}

export const useUIStore = create<UIState>((set) => ({
  activeSection: "history",
  setActiveSection: (activeSection) => set({ activeSection }),
  historyHost: "",
  setHistoryHost: (historyHost) => set({ historyHost }),
}));