import { useEffect } from "react";
import { Events } from "@wailsio/runtime";
import { useQueryClient } from "@tanstack/react-query";
import { isDesktop } from "./api";

// Subscribes to the core's batched "traffic" event and invalidates the history
// query so the table refreshes without polling.
export function useTrafficInvalidate() {
  const qc = useQueryClient();
  useEffect(() => {
    if (!isDesktop) return;
    const off = Events.On("traffic", () => {
      void qc.invalidateQueries({ queryKey: ["history"] });
    });
    return () => {
      off();
    };
  }, [qc]);
}