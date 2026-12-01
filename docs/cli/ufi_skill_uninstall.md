## ufi skill uninstall

Remove the installed skill (--agent, --dir)

### Synopsis

Remove <skills dir>/ufi/SKILL.md and the ufi skill directory for each agent
chosen with --agent (default claude; codex, agents, all), or for --dir.
Other files in that directory are kept; nothing is removed if SKILL.md
isn't the ufi skill, or if it is a symlink (from 'make skill') and --force
isn't given. --dry-run shows what would be removed without removing it.

```
ufi skill uninstall [flags]
```

### Examples

```
  ufi skill uninstall --agent all --dry-run
  ufi skill uninstall --agent all
  ufi skill uninstall --dir ~/.config/other-agent/skills
```

### Options

```
      --agent string   agents to install for: claude, codex, agents, all (comma-separated) (default "claude")
      --dir string     any other skills directory (instead of --agent)
  -n, --dry-run        show what would change, and change nothing
      --force          replace or remove a symlink at the target
  -h, --help           help for uninstall
```

### SEE ALSO

* [ufi skill](ufi_skill.md)	 - Print or install the agent skill for this version of ufi

