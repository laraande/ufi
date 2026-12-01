## ufi skill install

Install the skill for Claude Code, Codex, other agents (--agent, --dir)

### Synopsis

Write the skill to <skills dir>/ufi/SKILL.md for each agent chosen with
--agent (default claude; codex, agents, all; see 'ufi skill --help'), or
for --dir. An older copy of the ufi skill is replaced. A symlink (as 'make
skill' creates for development) is refused unless --force is given, and
anything that isn't the ufi skill is never replaced. A leading ~/ in --dir
is expanded. --dry-run runs the same checks and shows what would change
(and what would be refused, with the same exit code) without writing
anything.

```
ufi skill install [flags]
```

### Examples

```
  ufi skill install --dry-run      # show what would change
  ufi skill install
  ufi skill install --agent codex
  ufi skill install --agent claude,agents
  ufi skill install --dir ~/.config/other-agent/skills
```

### Options

```
      --agent string   agents to install for: claude, codex, agents, all (comma-separated) (default "claude")
      --dir string     any other skills directory (instead of --agent)
  -n, --dry-run        show what would change, and change nothing
      --force          replace or remove a symlink at the target
  -h, --help           help for install
```

### SEE ALSO

* [ufi skill](ufi_skill.md)	 - Print or install the agent skill for this version of ufi

