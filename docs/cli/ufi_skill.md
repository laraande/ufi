## ufi skill

Print or install the agent skill for this version of ufi

### Synopsis

Print the agent skill that teaches Claude Code, Codex or another agent that
reads the Agent Skills format (agentskills.io) how to use ufi. It is built
into this binary, so it always matches the commands of the installed ufi.

'ufi skill install' writes it where the agent finds personal skills; run it
again after upgrading ufi, and 'ufi skill uninstall' before uninstalling
ufi. --agent picks the agent (default claude):

  claude   $CLAUDE_CONFIG_DIR/skills or ~/.claude/skills
  codex    $CODEX_HOME/skills or ~/.codex/skills
  agents   ~/.agents/skills (vendor-neutral, read by several agents)
  all      all of the above

or --dir names any other skills directory.

In Claude Code the skill pre-approves 'ufi ...' commands (allowed-tools:
Bash(ufi *)), so Claude can run ufi without asking. Other agents may ignore
that line and use their own approval and sandbox settings. ufi never
changes your network and only sends the API key to your configured console;
its only local writes are this skill file, and install and uninstall only
ever replace or remove ufi's own skill (a SKILL.md with "name: ufi").

```
ufi skill [flags]
```

### Examples

```
  ufi skill                         # print it
  ufi skill install                 # for Claude Code
  ufi skill install --agent codex
  ufi skill install --agent all --dry-run
  ufi skill install --dir ~/.config/other-agent/skills
  ufi skill uninstall --agent all
```

### Options

```
  -h, --help   help for skill
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network
* [ufi skill install](ufi_skill_install.md)	 - Install the skill for Claude Code, Codex, other agents (--agent, --dir)
* [ufi skill uninstall](ufi_skill_uninstall.md)	 - Remove the installed skill (--agent, --dir)

