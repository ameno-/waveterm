// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "@playwright/test";
import fs from "node:fs/promises";
import path from "node:path";
import {
    closeWaveE2E,
    dismissOnboardingIfPresent,
    findPageByTestId,
    launchWaveE2E,
    WaveE2EApp,
} from "./helpers/waveterm-app";

test.describe("Wave AI smoke", () => {
    let wave: WaveE2EApp | undefined;

    test.afterEach(async () => {
        await closeWaveE2E(wave);
        wave = undefined;
    });

    test("launches isolated app and exposes AI panel test hooks", async () => {
        wave = await launchWaveE2E();
        await dismissOnboardingIfPresent(wave.app);

        await expect
            .poll(async () => fs.readFile(wave!.logPath, "utf8"), {
                message: "wavesrv should reach ready state",
            })
            .toContain("wavesrv ready signal received true");

        await expect
            .poll(async () => fs.readdir(wave!.dataDir), {
                message: "isolated data dir should be initialized",
            })
            .toContain("waveapp.log");

        const appName = await wave.app.evaluate(async ({ app }) => app.getName());
        expect(appName).toBe("Wave (Dev)");

        const page = await findPageByTestId(wave.app, "wave-ai-panel");
        await expect(page.getByTestId("wave-ai-panel")).toBeVisible();
        await expect(page.getByTestId("wave-ai-header")).toContainText("Wave AI");
        await expect(page.getByTestId("wave-ai-input")).toBeVisible();
        await expect(page.getByTestId("wave-ai-widget-context-toggle")).toBeVisible();

        const tracePath = path.join(wave.configDir, "logs", "ai-trace.jsonl");
        await expect(fs.stat(tracePath).then(() => true).catch(() => false)).resolves.toBe(false);
    });

    test("submits a deterministic AI message and writes trace events", async () => {
        wave = await launchWaveE2E();
        await dismissOnboardingIfPresent(wave.app);

        const page = await findPageByTestId(wave.app, "wave-ai-panel");
        const input = page.getByTestId("wave-ai-input");
        await input.click();
        await input.pressSequentially("Run the E2E fake AI smoke path");
        await expect(input).toHaveValue("Run the E2E fake AI smoke path");
        await expect(page.getByTestId("wave-ai-send-button")).toBeEnabled();
        await page.getByTestId("wave-ai-send-button").click();

        const tracePath = path.join(wave.configDir, "logs", "ai-trace.jsonl");
        await expect
            .poll(async () => fs.readFile(tracePath, "utf8"), {
                message: "AI trace file should include the deterministic submit lifecycle",
                timeout: 20_000,
            })
            .toContain("chat.post.complete");

        const traceLog = await fs.readFile(tracePath, "utf8");
        expect(traceLog).toContain("chat.request.accepted");
        expect(traceLog).toContain("chat.post.start");
        expect(traceLog).toContain("provider.step.start");
        expect(traceLog).toContain("provider.step.stop");
        expect(traceLog).toContain("chat.post.metrics");
        expect(traceLog).toContain("\"api_type\":\"e2e-fake\"");
        expect(traceLog).toContain("\"model\":\"e2e-fake\"");
    });
});
