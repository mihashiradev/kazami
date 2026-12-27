# Contributing to Kazami

Bug reports, ideas, translations and code are welcome.

## Report a bug or suggest an idea

Look through the [issues](https://github.com/mihashiradev/kazami/issues) first, then open a new one. For a bug, write:

- what you did, what you expected and what happened;
- the versions of the hub and the agent, and how the hub is installed;
- the lines of the log around the error. An error on a page shows the number of the request, and the log has the same number.

Remove keys, tokens and addresses from logs before you post them.

**Found a vulnerability?** Do not open a public issue. Report it privately in [Security → Report a vulnerability](https://github.com/mihashiradev/kazami/security/advisories/new).

## Set up

You need Go 1.27+ and Node 22+, and Docker for the integration tests.

| Command | What it does |
| --- | --- |
| `make` | Builds the interface, the hub and the agent into `bin/` |
| `npm run dev` | The interface on made-up data, without a hub. Add `?data=partial`, `min`, `empty` or `many` to the address to see a page with less or more data, `?data=full` to go back |
| `node tools/dev-hub.mjs http://localhost:5174` | A hub on this machine with its data in `data/dev` |
| `npm run dev:hub -- --port 5174` | The interface with live reload for that hub |

Where things are:

| Directory | What is inside |
| --- | --- |
| `cmd/` | The hub, the agent and the load generator |
| `internal/` | The code of the hub |
| `agent/`, `pkg/agentproto/` | The agent and its protocol |
| `src/`, `styles/` | The interface in Vue |
| `src/i18n/locales/`, `src/docs/` | Texts of the interface and the help in three languages |
| `deploy/` | Docker, Caddy and release files |
| `e2e/` | Tests in a real browser |

## Make a change

1. For anything bigger than a small fix, open an issue first, so that we agree on the solution before you spend time on it.
2. Fork the repository and make a branch from `main`.
3. Keep one topic in one pull request, and add tests for what you change.
4. Run the checks below.
5. Describe in the pull request what changes for the user. Add pictures if the interface changes.

Commit messages are in English and follow [Conventional Commits](https://www.conventionalcommits.org/): `fix(security): …`, `feat: …`, `docs: …`.

### Checks

| Command | When |
| --- | --- |
| `make check` | Always: linter, tests, dictionaries, types and help. The race detector needs a C compiler |
| `make integration` | You changed the hub or the agent. Needs Docker |
| `make e2e` | You changed sign-in, setup or the way pages work with the hub. Run `npx playwright install chromium` once |
| `make generate` | You changed SQL, the protocol, the API or the table of rights. Commit the result. Needs Docker |
| `make loadgen` | You changed how data is received or stored. See [deploy/load.sh](deploy/load.sh) |

A push runs only the quick checks (`ci.yml`). The race detector, `make e2e`, `make integration` and the images are checked by `full.yml`: for a release tag, or by hand in Actions → Full → Run workflow.

### Code and texts

- Comments, logs and errors in Go are in English.
- A text people see must exist in all languages. `npm run i18n:check` and `npm run docs:check` show what is missing; `--lang=de` checks one language: `node tools/i18n-check.mjs --lang=de`. Write the languages you know, and say in the pull request which ones need help.
- Corrections of a translation are welcome, also of a single word. The texts are in `src/i18n/locales/`, `src/docs/` and `internal/i18n/`; take English as the original.
- To add a language, open an issue first. What it needs is written at the top of [src/i18n/index.js](src/i18n/index.js).
- A change that users notice needs a line in [CHANGELOG.md](CHANGELOG.md) under "Unreleased".

## License of contributions

Kazami is distributed under the [GNU Affero General Public License 3.0](LICENSE). By sending a contribution you agree that it is distributed under the same terms, and confirm that you have the right to send it.

## Release

For maintainers:

1. Rename "Unreleased" in `CHANGELOG.md` to `## 1.0.0` and push it.
2. Push the tag: `git tag v1.0.0 && git push origin v1.0.0`. It builds the archives and the images, signs them and makes a draft of the release.
3. Wait until the Full workflow of the tag is green, then read the draft on GitHub and publish it. Hubs learn about the version within a day.

The images go to Docker Hub at step 2 and everybody can see them at once. The Helm charts go to GitHub Packages and are private until the packages are made public.
