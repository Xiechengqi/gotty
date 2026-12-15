import { expect, Page, test } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";

// End-to-end browser test for gotty-play media playback: a real OSC trigger
// sequence is typed into the shell, travels through the PTY and the WebSocket,
// and must produce the confirmation dialog and then the player overlay.
const SCRATCH = "/tmp/gotty-e2e-media";
const TOKEN = "e2e-media-token";

function oscPayload(id: string, path: string, token = TOKEN): string {
  const json = JSON.stringify({ v: 1, app: "gotty-media", id, path, token });
  return Buffer.from(json).toString("base64url");
}

async function typeLine(page: Page, text: string) {
  await page.keyboard.type(text);
  await page.keyboard.press("Enter");
}

// 1x1 red PNG
const PNG_BYTES = Buffer.from(
  "89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c489" +
    "0000000d49444154789c626001000000ffff03000006000557bfabd40000000049454e44ae426082",
  "hex",
);

test.beforeAll(() => {
  mkdirSync(SCRATCH, { recursive: true });
  writeFileSync(`${SCRATCH}/tiny.png`, PNG_BYTES);
});

test.beforeEach(async ({ page }) => {
  await page.goto("/");
  await page.locator(".xterm").click();
  await page.keyboard.press("Space");
  await page.keyboard.press("Backspace");
});

test("OSC trigger opens confirm dialog with real metadata, accept shows image viewer", async ({ page }) => {
  const payload = oscPayload("e2e-img-1", `${SCRATCH}/tiny.png`);
  // Emit the trigger exactly as the helper would.
  await typeLine(page, `printf '\\033]5399;${payload}\\007'`);

  const dialog = page.locator(".gotty-media-dialog");
  await expect(dialog).toBeVisible({ timeout: 10_000 });
  await expect(dialog).toContainText(`${SCRATCH}/tiny.png`);
  await expect(dialog).toContainText("image/png");

  await dialog.locator("button.primary").click();
  // Transfer of a tiny file completes quickly; the image viewer appears.
  const stage = page.locator(".gotty-media-stage");
  await expect(stage).toBeVisible({ timeout: 10_000 });
  await expect(stage.locator("img")).toBeVisible();

  // ESC closes the overlay.
  await page.keyboard.press("Escape");
  await expect(stage).not.toBeVisible();
});

test("wrong token is rejected and never opens a dialog", async ({ page }) => {
  const payload = oscPayload("e2e-bad-1", `${SCRATCH}/tiny.png`, "wrong-token");
  await typeLine(page, `printf '\\033]5399;${payload}\\007'`);
  // Error notification instead of a dialog.
  await expect(page.locator(".gotty-media-dialog")).not.toBeVisible({ timeout: 3_000 });
});

test("non-playable format offers download path rather than play", async ({ page }) => {
  writeFileSync(`${SCRATCH}/blob.xyz`, Buffer.alloc(2048, 7));
  const payload = oscPayload("e2e-dl-1", `${SCRATCH}/blob.xyz`);
  await typeLine(page, `printf '\\033]5399;${payload}\\007'`);
  const dialog = page.locator(".gotty-media-dialog");
  await expect(dialog).toBeVisible({ timeout: 10_000 });
  await expect(dialog.locator("button", { hasText: "Download" })).toBeVisible();
});
