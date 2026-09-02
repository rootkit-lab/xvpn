#!/usr/bin/env node
"use strict";

const { readBootstrap, markBootstrapConsumed } = require("./bootstrap");
const { appendAgentEvent } = require("./artifacts");
const { runHeadlessAgent, normalizeMode } = require("./agent-runner");

const BOOTSTRAP_DELAY_MS = 3500;

async function main() {
  const cwd = process.argv[2] || "/home/workspace/project";
  const boot = readBootstrap(cwd);
  if (!boot) {
    return;
  }
  markBootstrapConsumed(cwd);
  appendAgentEvent(cwd, { kind: "status", phase: "started", title: "started", text: "swarm bootstrap" });
  await new Promise((resolve) => setTimeout(resolve, BOOTSTRAP_DELAY_MS));
  const mode = normalizeMode(typeof boot.mode === "string" ? boot.mode : "agent");
  const model = typeof boot.model === "string" && boot.model.trim() ? boot.model.trim() : "";
  try {
    await runHeadlessAgent(cwd, String(boot.prompt), { mode, model, extRoot: __dirname });
  } catch (err) {
    appendAgentEvent(cwd, {
      kind: "error",
      title: "bootstrap",
      text: err instanceof Error ? err.message : "falha no bootstrap",
    });
    process.exitCode = 1;
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
