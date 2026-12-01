## ufi skill uninstall

Remove the installed skill

### Synopsis

Remove <dir>/ufi/SKILL.md and the ufi skill directory (<dir> is
~/.claude/skills by default). Nothing is removed if the directory holds
other files, if SKILL.md isn't the ufi skill, or if it is a symlink (from
'make skill') and --force isn't given.

```
ufi skill uninstall [flags]
```

### Examples

```
  ufi skill uninstall
  ufi skill uninstall --dir ~/.config/agent/skills
```

### Options

```
      --dir string   skills directory (default ~/.claude/skills)
      --force        replace or remove a symlink at the target
  -h, --help         help for uninstall
```

### SEE ALSO

* [ufi skill](ufi_skill.md)	 - Print or install the Claude Code skill for this version of ufi

