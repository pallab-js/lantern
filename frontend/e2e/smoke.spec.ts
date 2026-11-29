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
});
