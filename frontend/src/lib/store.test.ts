import { afterEach, describe, it, expect } from "vitest";
import { useUIStore } from "./store";

describe("UI store", () => {
  it("defaults to the history section", () => {
    expect(useUIStore.getState().activeSection).toBe("history");
  });

  it("switches the active section", () => {
    useUIStore.getState().setActiveSection("replay");
    expect(useUIStore.getState().activeSection).toBe("replay");
    useUIStore.getState().setActiveSection("history");
  });
});

afterEach(() => {
  useUIStore.getState().setTheme("dark");
});

describe("theme state", () => {
  it("defaults to the dark theme", () => {
    expect(useUIStore.getState().theme).toBe("dark");
  });

  it("switches to light and back", () => {
    useUIStore.getState().setTheme("light");
    expect(useUIStore.getState().theme).toBe("light");
    useUIStore.getState().setTheme("dark");
    expect(useUIStore.getState().theme).toBe("dark");
  });
});