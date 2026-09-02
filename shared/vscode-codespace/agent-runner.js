"use strict";

const fs = require("fs");
const { buildContext } = require("./context");
const { runTool } = require("./tools");
const { toolsForMode } = require("./tool-specs");
const { toolCardTitle } = require("./chat-ui");
const { writeArtifact, appendAgentEvent, fileDelta } = require("./artifacts");
const { resolveWorkspacePath } = require("./sandbox");
const { llmFetch } = require("./llm-client");

const MAX_AGENT_TURNS = 24;
const MAX_LLM_MSGS = 76;
const CEILING_PROMPT = "Teto de tools. Responda com o que já descobriu; não peça mais tools.";

function trimMessages(msgs) {
  if (!Array.isArray(msgs) || msgs.length <= MAX_LLM_MSGS) {
    return msgs;
  }
  return msgs.slice(-MAX_LLM_MSGS);
}

function safeParse(raw) {
  try {
    return JSON.parse(raw || "{}");
  } catch (_) {
    return {};
  }
}

function normalizeMode(mode) {
  const m = String(mode || "").toLowerCase();
  if (m === "ask" || m === "plan" || m === "debug") {
    return m;
  }
  return "agent";
}

async function runHeadlessAgent(cwd, userText, opts) {
  const extRoot = opts && opts.extRoot ? opts.extRoot : __dirname;
  const mode = normalizeMode(opts && opts.mode);
  const model = opts && opts.model ? String(opts.model) : "";
  const ctx = buildContext(cwd, "", extRoot);
  const messages = [{ role: "user", content: String(userText || "") }];
  const tools = toolsForMode(mode);

  appendAgentEvent(cwd, { kind: "status", phase: "thinking", title: "thinking", text: "headless agent" });

  for (let i = 0; i < MAX_AGENT_TURNS; i++) {
    appendAgentEvent(cwd, { kind: "status", phase: i ? "exploring" : "thinking" });
    const data = await llmFetch(cwd, "/api/xcodespaces/llm/chat", {
      messages: trimMessages(messages),
      context: ctx.text || "",
      tools,
      mode,
      model,
    });

    if (data.tool_calls && data.tool_calls.length) {
      messages.push({ role: "assistant", content: "", tool_calls: data.tool_calls });
      for (const tc of data.tool_calls) {
        let result = "";
        let parsed = {};
        let before = "";
        try {
          parsed = safeParse(tc.arguments);
          if (tc.name === "write_file" || tc.name === "apply_patch") {
            appendAgentEvent(cwd, { kind: "status", phase: "editing", title: tc.name, text: parsed.path || "" });
            try {
              before = fs.readFileSync(resolveWorkspacePath(cwd, parsed.path), "utf8");
            } catch (_) {
              before = "";
            }
          }
          result = await runTool(cwd, tc.name, tc.arguments, { extRoot });
        } catch (err) {
          result = err instanceof Error ? err.message : "tool falhou";
        }
        fileDelta(tc.name, parsed, before);
        const dump = writeArtifact(cwd, tc.name, toolCardTitle(tc.name, parsed), result);
        messages.push({
          role: "tool",
          tool_call_id: tc.id,
          name: tc.name,
          content: result,
        });
        appendAgentEvent(cwd, {
          kind: "tool",
          name: tc.name,
          title: toolCardTitle(tc.name, parsed),
          text: dump.preview,
        });
      }
      continue;
    }

    const reply = (data.text || "").trim() || "resposta vazia";
    appendAgentEvent(cwd, { kind: "reply", title: "assistant", text: reply });
    return reply;
  }

  const data = await llmFetch(cwd, "/api/xcodespaces/llm/chat", {
    messages: trimMessages(messages.concat([{ role: "user", content: CEILING_PROMPT }])),
    context: ctx.text || "",
    tools: [],
    mode: "ask",
    model,
  });
  const reply = (data.text || "").trim() || "resposta vazia";
  appendAgentEvent(cwd, { kind: "reply", title: "assistant", text: reply });
  return reply;
}

module.exports = { runHeadlessAgent, normalizeMode, trimMessages, safeParse };
