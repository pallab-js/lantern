import { create } from "zustand";

export type SectionId =
  | "history"
  | "intercept"
  | "replay"
  | "automate"
  | "sitemap"
  | "findings"
  | "rules"
  | "settings";

interface UIState {
  activeSection: SectionId;
  setActiveSection: (section: SectionId) => void;
}

export const useUIStore = create<UIState>((set) => ({
  activeSection: "history",
  setActiveSection: (activeSection) => set({ activeSection }),
}));