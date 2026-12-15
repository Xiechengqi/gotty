import { expect, Page, test } from "@playwright/test";
import { mkdirSync, writeFileSync, rmdirSync } from "node:fs";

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
  await page.locator(".file-browser-btn").waitFor();
  await page.locator(".xterm").click();
  await page.keyboard.press("Space");
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Control+u");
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
  await expect(stage.locator("img")).toHaveJSProperty("naturalWidth", 1);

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

test("browser previews files without shell setup and releases its range URL", async ({ page }) => {
  mkdirSync(SCRATCH + "/album", { recursive: true });
  writeFileSync(SCRATCH + "/album/readme.md", '# Hello\n\n**Preview**\n\n<img src=x onerror="alert(1)">');
  writeFileSync(SCRATCH + "/album/sample.txt", "first\nsecond");
  const wav = Buffer.alloc(160044);
  wav.write("RIFF");
  wav.writeUInt32LE(wav.length - 8, 4);
  wav.write("WAVEfmt ", 8);
  wav.writeUInt32LE(16, 16);
  wav.writeUInt16LE(1, 20);
  wav.writeUInt16LE(1, 22);
  wav.writeUInt32LE(16000, 24);
  wav.writeUInt32LE(32000, 28);
  wav.writeUInt16LE(2, 32);
  wav.writeUInt16LE(16, 34);
  wav.write("data", 36);
  wav.writeUInt32LE(wav.length - 44, 40);
  writeFileSync(SCRATCH + "/sample.wav", wav);
  await page.locator(".file-browser-btn").click();
  const dialog = page.locator("dialog.gfb");
  const select = (path: string) => dialog.locator('[data-path="' + path + '"]').click();
  await select("tiny.png");
  await expect(dialog.locator("img")).toHaveJSProperty("naturalWidth", 1);
  await page.keyboard.press("Space");
  await expect(dialog).toHaveClass(/quick/);
  await page.keyboard.press("Escape");
  await expect(dialog).not.toHaveClass(/quick/);
  await select("sample.wav");
  const audio = dialog.locator("audio");
  await expect.poll(() => audio.evaluate((a: HTMLAudioElement) => a.currentTime)).toBeGreaterThan(0);
  const url = await audio.getAttribute("src");
  const part = await page.request.get(url!, { headers: { Range: "bytes=1-3" } });
  expect(part.status()).toBe(206);
  expect((await part.body()).toString()).toBe("IFF");
  await select("album");
  await select("album/readme.md");
  await expect(dialog.locator("h1")).toHaveText("Hello");
  await expect(dialog.locator("img")).toHaveCount(0);
  expect((await page.request.get(url!)).status()).toBe(404);
  await page.keyboard.press("ArrowDown");
  await expect(dialog.locator(".source li")).toHaveCount(2);
  const downloading = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "Download selected file" }).click();
  expect((await downloading).suggestedFilename()).toBe("sample.txt");
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(page.locator(".xterm-helper-textarea")).toBeFocused();
});

test("mobile preview returns to the list and supports filter", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 720 });
  await page.locator(".file-browser-btn").click();
  const dialog = page.locator("dialog.gfb");
  await dialog.locator("input[type=search]").fill("tiny");
  await dialog.locator('[data-path="tiny.png"]').click();
  await expect(dialog.locator("img")).toHaveJSProperty("naturalWidth", 1);
  await expect(dialog.locator("nav")).toBeHidden();
  await dialog.getByLabel("Show files").click();
  await expect(dialog.locator("nav")).toBeVisible();
  await dialog.getByLabel("Close file browser").click();
});

test("video decodes and plays via the browser and the optional OSC helper", async ({ page }) => {
  const data = await page.evaluate(async () => {
    const c = document.createElement("canvas");
    const recorder = new MediaRecorder(c.captureStream(20), { mimeType: "video/webm" });
    const bytes = new Promise<number[]>(
      (resolve) =>
        (recorder.ondataavailable = async (e) =>
          resolve(Array.from(new Uint8Array(await e.data.arrayBuffer())))),
    );
    recorder.start();
    for (let i = 0; i < 10; i++) {
      c.getContext("2d")!.fillRect(i, 0, 1, 100);
      await new Promise((resolve) => setTimeout(resolve, 60));
    }
    recorder.stop();
    return bytes;
  });
  writeFileSync(SCRATCH + "/video.webm", Buffer.from(data));
  await page.locator(".file-browser-btn").click();
  await page.locator('[data-path="video.webm"]').click();
  await expect
    .poll(() => page.locator(".gfb video").evaluate((e: HTMLVideoElement) => e.currentTime))
    .toBeGreaterThan(0);
  await page.keyboard.press("Escape");
  const payload = oscPayload("real-webm", SCRATCH + "/video.webm");
  await typeLine(page, `printf '\\033]5399;${payload}\\007'`);
  await page.locator(".gotty-media-dialog button.primary").click();
  await expect
    .poll(() => page.locator(".gotty-media-stage video").evaluate((e: HTMLVideoElement) => e.currentTime))
    .toBeGreaterThan(0);
  await page.locator(".gotty-media-closebtn").click();
  await expect(page.locator(".gotty-media-stage")).toHaveCount(0);
});

test("socket-only browser opens at the root and can follow the shell cwd", async ({ page }) => {
  // Exercise the Hub adapter's capability on the real WebTTY wire without
  // running a separate Hub. No direct HTTP file URL should be requested.
  mkdirSync(SCRATCH + "/socket", { recursive: true });
  writeFileSync(SCRATCH + "/socket/stream.txt", "a".repeat(256 * 1024) + "\nlast line");
  writeFileSync(SCRATCH + "/socket/image.png", PNG_BYTES);
  let direct = false;
  page.on("request", (r) => {
    if (r.url().includes("/-/file?")) direct = true;
  });
  await page.routeWebSocket("**/ws*", (ws) => {
    const server = ws.connectToServer();
    server.onMessage((data) => {
      if (typeof data === "string" && data.startsWith("4"))
        data = data.replace('"file-browser":"direct"', '"file-browser":"socket"');
      ws.send(data);
    });
  });
  await page.reload();
  await page.locator(".xterm").click();
  await page.locator(".file-browser-btn").waitFor();
  await typeLine(page, "cd " + SCRATCH + "/socket");
  await page.locator(".file-browser-btn").click();
  const dialog = page.locator(".gfb");
  await expect(dialog.locator(".path")).toContainText(SCRATCH);
  await expect(dialog.getByLabel("Parent folder")).toBeDisabled();
  await expect(dialog.locator('[data-path="socket"]')).toBeVisible();
  await dialog.getByLabel("Terminal directory").click();
  await expect(dialog.locator(".path")).toContainText(SCRATCH + "/socket");
  await dialog.locator('[data-path="socket/image.png"]').click();
  await expect(dialog.locator("img")).toHaveJSProperty("naturalWidth", 1);
  await dialog.locator('[data-path="socket/stream.txt"]').click();
  await dialog.getByLabel("Read more").click();
  await expect(dialog.locator(".source li").last()).toHaveText("last line");
  await dialog.getByLabel("Parent folder").click();
  await dialog.getByLabel("Open folder socket").click();
  await expect(dialog.locator('[data-path="socket/image.png"]')).toBeVisible();
  expect(direct).toBe(false);
  await page.keyboard.press("Escape");
  await typeLine(page, "cd /tmp");
});

test("Finder layouts, keyboard, rotation, minimization and narrow windows", async ({ page }) => {
  writeFileSync(SCRATCH + "/.hidden.txt", "secret");
  writeFileSync(SCRATCH + "/code.go", "package main\nfunc f() {}");
  const d = page.locator(".gfb");
  await page.locator(".file-browser-btn").click();
  await d.locator('[data-path="tiny.png"]').waitFor();
  for (const width of [320, 375, 414, 768, 1280]) {
    await page.setViewportSize({ width, height: 740 });
    await page.emulateMedia({ colorScheme: width === 375 ? "dark" : "light" });
    await page.waitForTimeout(100);
    expect(await d.locator("header").evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBeTruthy();
    await page.screenshot({ path: "/tmp/gfb-" + width + ".png" });
  }
  await page.keyboard.press("Control+Shift+Period");
  await expect(d.locator('[data-path=".hidden.txt"]')).toBeVisible();
  for (const [i, mode] of ["grid", "list", "columns", "gallery"].entries()) {
    await page.keyboard.press("Control+" + (i + 1));
    await expect(d).toHaveAttribute("data-view", mode);
    await d.locator('[data-path="tiny.png"]').click();
    await expect(d.locator(".canvas img")).toBeVisible();
    await page.screenshot({ path: "/tmp/gfb-" + mode + ".png" });
  }
  await d.getByLabel("Rotate", { exact: true }).click();
  await expect(d.locator(".canvas img")).toHaveCSS("rotate", "90deg");
  await page.keyboard.press("Space");
  await expect(d).toHaveClass(/quick/);
  await page.keyboard.press("ArrowLeft");
  await expect(d).toHaveClass(/quick/);
  await page.keyboard.press("Escape");
  await d.getByLabel("Minimize", { exact: true }).click();
  await expect(d).not.toBeVisible();
  await page.locator(".file-browser-btn").click();
  await expect(d).toHaveAttribute("data-view", "gallery");
  await d.getByLabel("List", { exact: true }).click();
  await d.locator('[data-path="code.go"]').click();
  await expect(d.locator(".hljs-keyword").first()).toHaveText("package");
  await d.getByPlaceholder("Find in file").fill("func");
  await expect(d.locator(".match")).toHaveText("func f() {}");
});

test("file browser writes are scoped to the current folder", async ({ page }) => {
  const d = page.locator(".gfb"),
    name = "upload-" + Date.now();
  await page.locator(".file-browser-btn").click();
  await d.locator('[data-path="tiny.png"]').waitFor();
  await d.getByLabel("Actions", { exact: true }).click();
  page.once("dialog", (dialog) => dialog.accept(name));
  await d.getByText("New folder…").click();
  await d.getByLabel("Open folder " + name).click();
  await d.getByText("Empty folder").waitFor();
  const content = "test payload".repeat(1200);
  const data = await page.evaluateHandle((value) => {
    const data = new DataTransfer();
    data.items.add(new File([value], "upload.txt"));
    return data;
  }, content);
  await d.dispatchEvent("drop", { dataTransfer: data });
  await d.locator('[data-path$="/upload.txt"]').click({ button: "right" });
  page.once("dialog", (dialog) => dialog.accept("moved.txt"));
  await d.getByText("Rename…").click();
  await d.locator('[data-path$="/moved.txt"]').click();
  await expect(d.locator(".source li")).toHaveText(content);
  await d.getByLabel("Actions", { exact: true }).click();
  page.once("dialog", (dialog) => dialog.accept());
  await d.getByText("Delete…").click();
  await expect(d.getByText("Empty folder")).toBeVisible();
  rmdirSync(SCRATCH + "/" + name);
});

test("virtual list, range selection and filtering across pages", async ({ page }) => {
  const folder = SCRATCH + "/many";
  mkdirSync(folder, { recursive: true });
  for (let i = 0; i < 600; i++) writeFileSync(folder + "/" + i + ".txt", String(i));
  await page.locator(".file-browser-btn").click();
  const d = page.locator(".gfb");
  await d.locator('[data-path="many"]').click();
  await expect(d.locator(".caption")).toHaveText("600 items");
  expect(await d.locator("nav .item").count()).toBeLessThan(50);
  await d.locator('[data-path="many/1.txt"]').click();
  await d.locator('[data-path="many/4.txt"]').click({ modifiers: ["Shift"] });
  await expect(d.locator(".caption")).toHaveText("4 selected");
  await page.keyboard.press("Control+a");
  await expect(d.locator(".caption")).toHaveText("600 selected");
  await d.locator("input[type=search]").fill("599.txt");
  await page.keyboard.press("Enter");
  await expect(d.locator(".source li")).toHaveText("599");
});
