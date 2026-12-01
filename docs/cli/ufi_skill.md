## ufi skill

Print or install the Claude Code skill for this version of ufi

### Synopsis

Print the agent skill that teaches Claude Code (or another agent that reads
the Agent Skills format, agentskills.io) how to use ufi. It is built into
this binary, so it always matches the commands of the installed ufi.

'ufi skill install' writes it to ~/.claude/skills/ufi/SKILL.md, where Claude
Code finds personal skills; run it again after upgrading ufi. The skill
pre-approves 'ufi ...' commands (allowed-tools: Bash(ufi *)), so Claude can
run ufi without asking each time. ufi never changes your network and only
sends the API key to your configured console; its only local writes are
this skill file, and install and uninstall only ever replace or remove
ufi's own skill (a SKILL.md with "name: ufi").

```
ufi skill [flags]
```

### Examples

```
  ufi skill                    # print it
  ufi skill install            # into ~/.claude/skills/ufi/
  ufi skill install --dir ~/.config/agent/skills
  ufi skill uninstall
```

### Options

```
  -h, --help   help for skill
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network
* [ufi skill install](ufi_skill_install.md)	 - Install the skill into ~/.claude/skills (or --dir)
* [ufi skill uninstall](ufi_skill_uninstall.md)	 - Remove the installed skill

