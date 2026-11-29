import { expect, test } from "@playwright/test";

test("app shell renders and navigation works", async ({ page }) => {
  await page.goto("/");

  await expect(page.getByRole("navigation", { name: "Primary" })).toBeVisible();
  await expect(page.getByRole("button", { name: "History", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );

  await page.getByRole("button", { name: "Scope", exact: true }).click();
  await expect(page.getByRole("button", { name: "Scope", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByText("No scope rules. Everything is in scope.")).toBeVisible();

  await page.getByRole("button", { name: "Findings", exact: true }).click();
  await expect(page.getByText("New finding")).toBeVisible();

  await page.getByRole("button", { name: "Rules", exact: true }).click();
  await expect(page.getByText("Live tester")).toBeVisible();

  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "CA certificate" })).toBeVisible();
  await expect(page.getByLabel("Listen address")).toHaveValue("127.0.0.1:8080");

  await page.getByRole("button", { name: "light", exact: true }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await page.getByRole("button", { name: "dark", exact: true }).click();
});
