import { describe, it, expect } from "vitest";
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