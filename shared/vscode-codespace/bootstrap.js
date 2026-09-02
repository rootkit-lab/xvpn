"use strict";

const fs = require("fs");
const path = require("path");

function bootstrapPath(root) {
  return path.join(root || "", ".cursor", "agent", "bootstrap.json");
}

function readBootstrap(root) {
  if (!root) {
    return null;
  }
  try {
    const raw = fs.readFileSync(bootstrapPath(root), "utf8");
    const data = JSON.parse(raw);
    if (!data || data.consumed || !data.prompt) {
      return null;
    }
    return data;
  } catch (_) {
    return null;
  }
}

function markBootstrapConsumed(root) {
  const file = bootstrapPath(root);
  try {
    const data = JSON.parse(fs.readFileSync(file, "utf8"));
    data.consumed = true;
    fs.writeFileSync(file, JSON.stringify(data) + "\n", "utf8");
  } catch (_) {
    /* ignore */
  }
}

module.exports = { bootstrapPath, readBootstrap, markBootstrapConsumed };
