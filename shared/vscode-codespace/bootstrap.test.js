"use strict";

const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const test = require("node:test");
const assert = require("node:assert/strict");
const { readBootstrap, markBootstrapConsumed, bootstrapPath } = require("./bootstrap");

test("readBootstrap ignora consumed", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "xcs-boot-"));
  const file = bootstrapPath(root);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify({ v: 1, prompt: "hi", consumed: true }) + "\n");
  assert.equal(readBootstrap(root), null);
});

test("readBootstrap devolve prompt activo", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "xcs-boot-"));
  const file = bootstrapPath(root);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify({ v: 1, prompt: "scan", model: "m", consumed: false }) + "\n");
  const boot = readBootstrap(root);
  assert.equal(boot.prompt, "scan");
  assert.equal(boot.model, "m");
});

test("markBootstrapConsumed", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "xcs-boot-"));
  const file = bootstrapPath(root);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify({ v: 1, prompt: "x", consumed: false }) + "\n");
  markBootstrapConsumed(root);
  assert.equal(readBootstrap(root), null);
});
