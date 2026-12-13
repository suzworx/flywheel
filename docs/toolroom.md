# Tool room

The Tool room is the part of flywheel that knows what a project is built from and which tooling it has.
It starts with a profile of the repository, read from file markers alone, and the later steps (gaps, scaffold and discover) read that profile.
The design is in [design/toolroom.md](design/toolroom.md).

## The profile command

```
flywheel toolroom profile [--json] [--dir DIR]
```

`profile` reads the markers in the repository root and in each first-level directory, writes them to `.flywheel/toolroom/profile.json` (atomically, creating the directory), and prints one line per category:

```
stacks: python+fastapi (agent), rails (app_rails)
tests: pytest (agent), minitest (app_rails), playwright (e2e)
ui: rails-views (app_rails)
deploy: railway (root), docker (app_rails)
runners: uv (agent)
ci: ci.yml
skills: claude:x
agents: hw-builder
docs: AGENTS.md
wrote .flywheel/toolroom/profile.json
```

- `--json` prints the profile as indented JSON on stdout; the write note goes to stderr so the output stays valid JSON.
- `--dir DIR` profiles another directory (default `.`).
- Exit codes: 0 ok, 1 error (for example an unreadable marker file), 2 usage (no subcommand, an unknown one, or extra arguments).

The detection is deterministic: no model is consulted, and every list is sorted with no duplicates.
A `package.json` that does not parse is not an error: a UTF-8 BOM is stripped, and a broken file is searched as text for each `"name":` key.
A marker path whose parent is a regular file counts as absent.

## Markers

The root (Dir `""`) and each first-level directory (Dir is its name) are scanned.
Dot-directories, `node_modules` and `vendor` are never scanned.
The evidence recorded for a detection is the first marker path that matched, repo-relative with forward slashes.

| Category | Name | Marker |
| --- | --- | --- |
| stacks | `go` | `go.mod` |
| stacks | `rails` | `Gemfile` beside `config/application.rb` (evidence is `config/application.rb`) |
| stacks | `ruby` | `Gemfile` alone |
| stacks | `python` | `pyproject.toml` or `requirements.txt` |
| stacks | `fastapi`, `django` | a Python file above mentions the framework |
| stacks | `node` | `package.json` |
| stacks | `react`, `next`, `vite` | `package.json` lists it in `dependencies` or `devDependencies` |
| stacks | `rust` | `Cargo.toml` |
| tests | `go-test` | `go.mod` |
| tests | `minitest` | a Rails app with a `test/` directory |
| tests | `rspec` | `spec/` |
| tests | `pytest` | a Python file above mentions `pytest` |
| tests | `playwright` | `playwright.config.ts` or `playwright.config.js` |
| tests | `vitest`, `jest` | `package.json` lists it in `dependencies` or `devDependencies` |
| ui | `rails-views` | `app/views/` |
| ui | `web-ui` | `package.json` lists `react`, `next` or `vite` |
| deploy | `docker` | `Dockerfile` |
| deploy | `railway` | `railway.json` or a `railway/` directory (one target; the first found is the evidence) |
| deploy | `vercel` | `vercel.json` |
| deploy | `fly` | `fly.toml` |
| deploy | `procfile` | `Procfile` |
| runners | `task` | `Taskfile.yml`, `Taskfile.yaml`, `taskfile.yml` or `taskfile.yaml` |
| runners | `just` | `justfile`, `Justfile` or `.justfile` |
| runners | `make` | `Makefile` |
| runners | `uv` | `uv.lock` |
| runners | `poetry` | `poetry.lock`, or a `pyproject.toml` that has a `[tool.poetry]` table |
| runners | `pnpm`, `yarn`, `npm` | `pnpm-lock.yaml`, `yarn.lock`, `package-lock.json` |
| ci | file names | `.github/workflows/*.yml` and `*.yaml` (root only) |
| skills | `claude:<name>`, `opencode:<name>` | directory names under `.claude/skills/` and `.opencode/skills/` (root only) |
| agents | file names | `.claude/agents/*.md`, without the `.md` (root only) |
| docs | file names | `AGENTS.md`, `CLAUDE.md`, `README.md` at the root |

## profile.json

Each of `stacks`, `tests`, `ui`, `deploy` and `runners` is a list of detections; `ci`, `skills`, `agents` and `docs` are lists of names.
A detection has `name`, `dir` (`""` for the root) and `evidence`.
An empty category is `[]`, never `null`.

```json
{
  "stacks": [
    { "name": "fastapi", "dir": "agent", "evidence": "agent/pyproject.toml" },
    { "name": "python", "dir": "agent", "evidence": "agent/pyproject.toml" },
    { "name": "rails", "dir": "app_rails", "evidence": "app_rails/config/application.rb" }
  ],
  "tests": [
    { "name": "pytest", "dir": "agent", "evidence": "agent/pyproject.toml" },
    { "name": "minitest", "dir": "app_rails", "evidence": "app_rails/test" },
    { "name": "playwright", "dir": "e2e", "evidence": "e2e/playwright.config.ts" }
  ],
  "ui": [
    { "name": "rails-views", "dir": "app_rails", "evidence": "app_rails/app/views" }
  ],
  "deploy": [
    { "name": "railway", "dir": "", "evidence": "railway" },
    { "name": "docker", "dir": "app_rails", "evidence": "app_rails/Dockerfile" }
  ],
  "runners": [
    { "name": "uv", "dir": "agent", "evidence": "agent/uv.lock" }
  ],
  "ci": ["ci.yml"],
  "skills": ["claude:x"],
  "agents": ["hw-builder"],
  "docs": ["AGENTS.md"]
}
```

The file is written to `.flywheel/toolroom/profile.json` under `--dir`, and it is a generated file: rerun `flywheel toolroom profile` rather than editing it.
