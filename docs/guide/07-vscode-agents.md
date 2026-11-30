# 7. Connecting VS Code, Claude Code and Codex

NOVA's "VS Code face" needs **no VS Code extension of its own**. The Bridge watches what the official
Claude Code and Codex tools already write to disk.

## 7.1 Agent state and narration: session logs

| Agent | Folder the Bridge tails (read-only) |
|---|---|
| Claude Code (CLI or VS Code extension) | `%USERPROFILE%\.claude\projects\**\*.jsonl` |
| Codex (CLI or VS Code extension) | `%USERPROFILE%\.codex\sessions\**\*.jsonl` |

`CLAUDE_CONFIG_DIR` and `CODEX_HOME` are respected. Each new line is decoded by `decodeAgentRecord()` in
`bridge/bridge/agent.go` into coarse events:

| What happens in the agent | NOVA state | Face |
|---|---|---|
| A turn starts or reasoning runs | `thinking` | Thinking dots (Claude) or a scan line (Codex) |
| A tool or command runs | `coding` / `running` / `testing` | Focused face |
| It asks you a question or a permission | `waiting` | "Wait" hand |
| The turn ends cleanly | `success` | Jump + OK hand, and the answer is read aloud |
| An error is reported | `error` | Shake + "no" hand |

Which agent it was decides the face: Claude's is amber and round, Codex's is green and square. If a game
is running, the Gaming face wins.

The tailer is bounded: incomplete lines wait, and huge lines (tool output) are skipped without being kept
in memory. **Narration uses only the final public assistant message.** Code blocks, tables, URLs and
anything that looks like a credential are removed or the whole message is skipped
(`sensitiveNarration`). It is a conservative filter, not a full DLP system. If you work on secrets, turn
narration off in the settings.

## 7.2 Quota bars: Claude

The Claude Code VS Code extension does not run a status line, so the documented `statusLine` hook never
fires there. We tested this. Instead, the extension has a setting that starts Claude through a wrapper
program:

```jsonc
// VS Code settings.json
"claudeCode.claudeProcessWrapper": "C:\\NOVA\\Bridge\\NOVA-Claude-Wrapper.exe"
```

`NOVA-Claude-Wrapper.exe` starts the real Claude process and passes all input and output through
unchanged. It looks only at `rate_limit_event` messages in the output, and writes the 5-hour and 7-day
percentages and reset times to `%LOCALAPPDATA%\NOVA Bridge\claude-quota.json`. Nothing else is stored,
and no credentials are touched.

For the Claude Code **CLI** in a terminal, `bridge/claudeadapter` does the same job from the documented
hooks. Build it as `NOVA-Claude-Adapter.exe` and add it to `~/.claude/settings.json`:

```jsonc
"statusLine": { "type": "command", "command": "C:\\NOVA\\Bridge\\NOVA-Claude-Adapter.exe statusline" },
"hooks": { "Notification": [ { "hooks": [ { "type": "command", "command": "C:\\NOVA\\Bridge\\NOVA-Claude-Adapter.exe permission" } ] } ] }
```

`statusline` writes the quota file and prints a one-line status. `permission` turns a permission prompt
into NOVA's "waiting" face.

**Values are never invented.** If no fresh reading exists, the bar shows `--`, not a guess. Reset timers
count down on the device between updates and are dropped once they pass.

## 7.3 Quota bars: Codex

The Bridge finds the running `codex.exe` (or the path in `%LOCALAPPDATA%\NOVA Bridge\codex-path.txt`)
and asks it for rate limits through `codex app-server` over JSON-RPC on stdin/stdout. Codex quota found in
session logs is used as a fallback.

## 7.4 Touch back to the PC

The device can't open a connection to the PC, so the Bridge polls it: `home buddyui poll 0|1` returns
`NOVA TOUCH EVENT n`. The events are:

- listen
- wake toggle
- talk
- joke
- **stop**: tap while speaking clears every queued sentence on both sides at once.

## 7.5 What NOVA never does

- It never approves a permission request for the agent. "Waiting" only shows that a decision is needed.
- It never reads your prompts, the agent's tool arguments or tool results, or credential files.

Next: [8. Voice](08-voice.md)
