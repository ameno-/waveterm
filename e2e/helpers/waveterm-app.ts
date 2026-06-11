// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

import { ElectronApplication, Page, _electron as electron, expect } from "@playwright/test";
import electronExecutablePath from "electron";
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export type WaveE2EApp = {
    app: ElectronApplication;
    rootDir: string;
    dataDir: string;
    configDir: string;
    logPath: string;
};

export async function launchWaveE2E(): Promise<WaveE2EApp> {
    const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
    const tempDir = await fs.mkdtemp(path.join(os.tmpdir(), "waveterm-e2e-"));
    const dataDir = path.join(tempDir, "data");
    const configDir = path.join(tempDir, "config");
    await fs.mkdir(dataDir, { recursive: true });
    await fs.mkdir(configDir, { recursive: true });

    const app = await electron.launch({
        executablePath: electronExecutablePath as unknown as string,
        cwd: rootDir,
        args: ["."],
        env: {
            ...process.env,
            WAVETERM_E2E: "1",
            WAVETERM_E2E_FAKE_AI: "1",
            WAVETERM_DATA_HOME: dataDir,
            WAVETERM_CONFIG_HOME: configDir,
            WAVETERM_NOCONFIRMQUIT: "1",
            WAVETERM_NOPING: "1",
            WCLOUD_PING_ENDPOINT: "https://ping-dev.waveterm.dev/central",
            WCLOUD_ENDPOINT: "https://api-dev.waveterm.dev/central",
            WCLOUD_WS_ENDPOINT: "wss://wsapi-dev.waveterm.dev",
        },
    });

    const waveApp = {
        app,
        rootDir,
        dataDir,
        configDir,
        logPath: path.join(dataDir, "waveapp.log"),
    };
    await waitForLog(waveApp.logPath, "wave-ready init time", 45_000);
    return waveApp;
}

export async function closeWaveE2E(wave: WaveE2EApp | undefined) {
    if (!wave) {
        return;
    }
    await wave.app.close().catch(() => {});
    await fs.rm(path.dirname(wave.dataDir), { recursive: true, force: true }).catch(() => {});
}

export async function waitForLog(logPath: string, text: string, timeoutMs: number) {
    const deadline = Date.now() + timeoutMs;
    let lastContent = "";
    while (Date.now() < deadline) {
        try {
            lastContent = await fs.readFile(logPath, "utf8");
            if (lastContent.includes(text)) {
                return lastContent;
            }
        } catch {
            // waveapp.log is created asynchronously by the Electron main process.
        }
        await new Promise((resolve) => setTimeout(resolve, 250));
    }
    throw new Error(`Timed out waiting for ${JSON.stringify(text)} in ${logPath}\n${lastContent.slice(-4000)}`);
}

export async function findPageByTestId(app: ElectronApplication, testId: string): Promise<Page> {
    const deadline = Date.now() + 20_000;
    let lastPageCount = 0;
    while (Date.now() < deadline) {
        const pages = [...app.windows(), ...app.context().pages()];
        lastPageCount = pages.length;
        for (const page of pages) {
            if (await page.getByTestId(testId).count().catch(() => 0)) {
                return page;
            }
        }
        await new Promise((resolve) => setTimeout(resolve, 250));
    }
    expect(lastPageCount, `No Playwright page exposed test id ${testId}`).toBeGreaterThan(0);
    throw new Error(`Timed out finding page with data-testid=${testId}`);
}

export async function dismissOnboardingIfPresent(app: ElectronApplication) {
    const deadline = Date.now() + 15_000;
    while (Date.now() < deadline) {
        let acted = false;
        let hasModalBackdrop = false;
        const pages = [...app.windows(), ...app.context().pages()];
        for (const page of pages) {
            hasModalBackdrop ||= (await page.locator(".modal-backdrop").count().catch(() => 0)) > 0;

            const skipButton = page
                .getByTestId("wave-onboarding-skip-button")
                .or(page.getByRole("button", { name: /Skip Feature Tour/ }));
            if (await skipButton.count().catch(() => 0)) {
                await skipButton.first().click();
                acted = true;
                continue;
            }

            const continueButton = page
                .getByTestId("wave-onboarding-continue-button")
                .or(page.getByRole("button", { name: "Continue" }));
            if (await continueButton.count().catch(() => 0)) {
                await continueButton.first().click();
                acted = true;
                continue;
            }
        }
        if (!acted && !hasModalBackdrop) {
            return;
        }
        await new Promise((resolve) => setTimeout(resolve, 250));
    }
}
