# cadre CLI

## Skills

| Skill | When | Install |
| --- | --- | --- |
| `golang-backend-skills:go-implement` | Writing or changing Go code | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-idiomatic` | Go errors, values, interfaces or collections | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-design` | Package boundaries, responsibilities or interfaces | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-testing` | Go unit tests, table tests or doubles | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-integration-testing` | Tests that run commands against a test HTTP server | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-integrations` | Calls to the Cadre API, GitHub, `fly` or `vercel`: timeouts, retries, failures | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-http` | HTTP requests, responses or their JSON | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-security` | Login, API keys, tokens, or untrusted server text and URLs | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-concurrency` | Goroutines, channels, signals or cancellation | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-service` | Configuration, command wiring or shutdown on a signal | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-debugging` | A Go bug, panic, hang or flaky test with an unclear cause | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-build` | Go version, modules, build flags or GoReleaser builds | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `golang-backend-skills:go-performance` | A slow command, or high memory use | `claude plugin install go-backend-skills@anthropic-plugin-directory` |
| `engineering-review:engineering-principles` | Writing or reviewing any code | `claude plugin install engineering-review@cadre` |
| `engineering-review:break-check` | A task's tests are green, before a pull request, or `.break-check.json` changes | `claude plugin install engineering-review@cadre` |
| `engineering-review:review-companion` | Reviewing a branch, pull request or commit range | `claude plugin install engineering-review@cadre` |
| `engineering-review:docs-pages` | Writing or reviewing a page in `docs/` | `claude plugin install engineering-review@cadre` |
| `security-audit:security-audit` | Security questions, or a review of credentials, downloads, subprocesses or terminal output | `claude plugin install security-audit@cadre` |
| `cadre:cadre` | Cadre projects, milestones, specs or releases | `claude plugin install cadre@cadre` |
| `cadre:pr-description` | Writing or editing a pull request's title or description | `claude plugin install cadre@cadre` |
| `superpowers:brainstorming` | Designing a new command or behavior | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:writing-plans` | Planning multi-step work from a spec | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:executing-plans` | Carrying out a written plan in the current session | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:subagent-driven-development` | Carrying out a plan with subagents | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:using-git-worktrees` | Starting work that needs its own checkout | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:test-driven-development` | Any feature or bug fix, before the code | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:systematic-debugging` | Any bug or test failure, before a fix | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:verification-before-completion` | Before saying work is done, committing or opening a pull request | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:requesting-code-review` | Before merging finished work | `claude plugin install superpowers@claude-plugins-official` |
| `superpowers:receiving-code-review` | Acting on review feedback | `claude plugin install superpowers@claude-plugins-official` |
| `vercel:vercel-cli` | Code that runs the `vercel` command | `claude plugin install vercel@claude-plugins-official` |
| `vercel:deployments-cicd` | How `cadre deploy` builds and promotes Vercel apps | `claude plugin install vercel@claude-plugins-official` |
| `design:ux-copy` | Help text, prompts or error messages | `claude plugin install design@knowledge-work-plugins` |
| `gh-stack` | Splitting work into stacked pull requests | committed in `.agents/skills/` |
| `mattpocock-skills:writing-for-agents` | Editing `AGENTS.md` or `CLAUDE.md` | `claude plugin install mattpocock-skills@claude-plugins-official` |
| `mattpocock-skills:codebase-design` | Designing a module's interface | `claude plugin install mattpocock-skills@claude-plugins-official` |
| `mattpocock-skills:domain-modeling` | Naming domain terms or recording decisions | `claude plugin install mattpocock-skills@claude-plugins-official` |
| `mattpocock-skills:research` | Checking facts about an outside API or tool | `claude plugin install mattpocock-skills@claude-plugins-official` |

Load each skill whose When fits the work before starting it, and name them in every subagent brief.
