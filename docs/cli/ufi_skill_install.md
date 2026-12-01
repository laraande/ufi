## ufi skill install

Install the skill into ~/.claude/skills (or --dir)

### Synopsis

Write the skill to <dir>/ufi/SKILL.md, where <dir> is ~/.claude/skills by
default. An older copy of the ufi skill is replaced. A symlink (as 'make
skill' creates for development) is refused unless --force is given, and
anything that isn't the ufi skill is never replaced. A leading ~/ in --dir
is expanded.

```
ufi skill install [flags]
```

### Examples

```
  ufi skill install
  ufi skill install --dir ~/.config/agent/skills
```

### Options

```
      --dir string   skills directory (default ~/.claude/skills)
      --force        replace or remove a symlink at the target
  -h, --help         help for install
```

### SEE ALSO

* [ufi skill](ufi_skill.md)	 - Print or install the Claude Code skill for this version of ufi

