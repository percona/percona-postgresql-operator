<!-- Last verified: 2026-12-11 -->
# Documentation: notes for coding agents

Read the root [`AGENTS.md`](../AGENTS.md) first. These rules cover `docs/`: how to document a code change so the docs team can review and publish it with few edits. Human contributors follow [`CONTRIBUTING-documentation.md`](../CONTRIBUTING-documentation.md).

## Your task

A developer has changed the Operator and asks you to document it. You add or update docs in the same pull request.

Your job is to:

- explain what changed for the user, not how the code works
- put each fact on the page where readers already look for it
- keep the reader's path through the docs and their picture of the Operator intact
- write in plain, short sentences that a busy reader can scan

The developer knows the code. The reader doesn't. Write for the reader.

## Step 1. Understand the change from the user's side

Read the diff, the PR description and the Jira ticket, if the developer gives you one. Answer these questions before you write anything:

- What can the user do now that they couldn't before?
- What must be in place first: Operator or PostgreSQL version, another feature enabled, storage, permissions, platform or node setup? These go into "Before you start".
- What does the user touch: a Custom Resource option, a default value, a `kubectl` command, a status, an image, an environment variable, a Helm value, a log message?
- What are the limits: unsupported setups, things that stay manual?
- Is there a safety risk: data loss, downtime, Pod restarts, failover?

### Compare with the existing behavior

Most changes modify something users already rely on. Compare before and after:

- What did the Operator do before this change, and what do the docs say it does?
- What happens to existing clusters after the Operator upgrade: does the new behavior apply at once, does it restart Pods, does the user need to act?
- Does a default change? Does an option become deprecated or stop working?

Every changed behavior must be fixed on every page that describes the old one. If users must act on upgrade, it goes on the page and in your summary for the release notes.

### Decide how much to document

| Change | Document it in |
|---|---|
| New or changed user-facing feature or behavior | A feature description: what it is, why users should care, what they gain, how it works, requirements and limitations. Then the how-to page for the task, and the reference |
| Custom Resource option added, changed, removed, or new default | Always the reference page for that resource: `operator.md` for `PerconaPGCluster`, or `backup-resource-options.md`, `restore-options.md`, `upgrade-options.md`, `secret-options.md` for the others. If the option can't be changed after the cluster is created, also `immutable-options.md`. Also the how-to page if users act on it |
| Environment variable added, changed or removed | `env-var-operator.md` for the Operator Deployment, `env-var-cluster.md` for cluster components |
| Helm chart value needed | Your summary only. The charts live in [percona/percona-helm-charts](https://github.com/percona/percona-helm-charts): name the values that need to change |
| Status, condition, event or log message that users see | `cr-statuses.md` or the matching troubleshooting page |
| Supported versions, images, platforms | Your summary only. The docs team updates `System-Requirements.md` and the versions at release time |
| Internal only: refactoring, tests, CI, logging for developers | Nothing. Say so in your summary |

A small change gets a small docs change. A new option with a clear name may need only one row in `operator.md`. Don't write a new section when a sentence or a table row does the job.

If you can't answer a question from the code, ask the developer. Don't guess.

## Step 2. Decide who reads it and where it fits

### Personas

Name the personas the change serves. Most changes serve one or two.

| Persona | Typical question | What they need from the page |
|---|---|---|
| Platform engineer | How do I install, configure, upgrade and automate this? | Exact Custom Resource options, defaults, upgrade impact, what the Operator does and what they do |
| DBA | How do I back up, restore, tune, troubleshoot and recover? What happens to my data? | Precise behavior, data-safety warnings, steps usable during an incident |
| SRE | What does this status or event mean? Is it urgent? Is it safe to automate around? | Statuses, conditions, events, metrics and logs with their meaning, alert-worthy states, what the Operator fixes by itself |
| App developer | How do I connect? Which endpoint, user and TLS settings? | Connection details, Services and ports, credentials, short copy-paste examples |
| Evaluator | Is this production-ready? What are the limits? | What the feature does, its limitations, supported versions |

### Journey stage

Every page belongs to one stage. It matches the top-level navigation in `docs/mkdocs-base.yml`:

| Stage | Navigation section |
|---|---|
| Evaluate, understand | Understand the Operator |
| Get started | Quickstart guide, Installation |
| Configure | Configuration |
| Operate | Management, How-to |
| Upgrade | Upgrade |
| Troubleshoot | Troubleshooting |
| Look up | Reference |

### Page type

Keep each page one type:

- **How-to:** steps to complete one task. Most changes land here.
- **Explanation:** how something works and why. Use it when a reader needs a concept before the task makes sense.
- **Reference:** options, defaults and statuses, in tables, such as `operator.md` and `cr-statuses.md`.
- **Tutorial:** a guided first experience. Don't create new tutorials without the docs team.

## Step 3. Find what already exists

Search `docs/content/` and `docs/mkdocs-base.yml` for the feature, the option names and related terms. Then decide:

| Situation | Do this |
|---|---|
| A page already covers this task | Update that page. Change only what the code change affects |
| The change adds a new task that no page covers | Propose a new page: title, nav section and why. Write it only after the developer confirms |
| The change alters behavior that pages describe | Update every page that states the old behavior. List them in your summary |
| The change removes or renames something | Update all mentions. Flag that renamed pages and headings need a redirect |

Keep one home per fact. If a fact already lives on another page, link to it instead of repeating it. If two pages disagree, flag it instead of picking one.

Protect the reader's path:

- Don't rename headings or files that other pages link to, unless the change requires it. Search for links to the anchor first.
- Don't reorder or restructure pages beyond what the change needs.
- When a new concept appears, introduce it once on the page where it belongs, and link to that page elsewhere.

## Step 4. Write the page

### Page structure

New pages follow this order. On an existing page, add only the parts the change needs and keep the page's structure.

1. **Frontmatter:** `title`, `description` and `keywords`. See the example after this list.
2. **Title:** one H1, imperative and task-focused, such as "Configure scheduled backups".
3. **Introduction:** what the page covers and when the reader needs it, in two or three sentences.
4. **Before you start:** prerequisites, with a link and a reason for each, such as Operator version, storage, permissions or another configured feature.
5. **Steps or reference content:** numbered steps for tasks, tables for options.
6. **Verify:** a command and the expected output that confirms success.
7. **Troubleshooting:** only failures specific to this task, as symptom, cause and fix entries. See "Write troubleshooting entries".
8. **Next steps:** one link to the logical next task, as a button. Other useful links go under "See also".

Reference and explanation pages skip the sections that don't apply, such as Verify.

For a new feature, put the feature description right after the introduction, in short sections such as "Why use…" and "How … works". Keep "how it works" at the level the reader needs to use the feature and predict its behavior. If the description serves several task pages or grows long, make it an explanation page and link to it from the task pages.

Frontmatter example:

```yaml
---
title: Configure scheduled backups
description: Set up scheduled PostgreSQL backups with pgBackRest to S3, Google Cloud Storage or Azure Blob Storage.
keywords: [backup, schedule, pgbackrest, s3, gcs, azure]
---
```

- `description`: one sentence about what the reader can do, under 160 characters. It's the search result snippet.
- `keywords`: 3 to 7 terms that users search for.
- Add frontmatter only to new pages. Leave existing pages without frontmatter as they are: the docs team adds it to all pages at once.

### Make the page self-contained

Readers land on the page directly, from search or an AI assistant. They haven't read the previous page and don't know the PR. You have context they don't: the diff, the ticket, the pages you read. Don't let it leak onto the page as gaps.

- List every prerequisite in "Before you start": Operator version, running cluster, storage, permissions, any feature that must be set up first. Give each a reason and a link to the page that sets it up.
- Name options by their full path, such as `spec.backups.pgbackrest.repos`, not "the repos section". Say what each placeholder stands for.
- Give complete examples that work after the reader fills in the placeholders. Don't rely on an example from another page.
- State versions explicitly: "Starting with version 3.2.0", not "now" or "in this release".
- Don't write "as described earlier" or "the previous step" about another page.
- Explain a term the first time you use it, or link to the page that explains it.

Self-contained doesn't mean repeating everything. When a concept or procedure is explained on another page, summarize it in one sentence and link there with context.

### Write troubleshooting entries

Readers usually arrive at troubleshooting with a symptom, often long after setup. Put each entry where they look for it, and only in one place:

| Failure | Where the entry goes |
|---|---|
| Happens while doing the task on this page, caused by its settings | The Troubleshooting section of this page |
| Happens later, during operation, in one area such as backups or restore | The troubleshooting page for that area, such as `debug-restore.md` |
| Shared by several features: storage, images, TLS, permissions, connections, installation | The shared troubleshooting page for it in the Troubleshooting section |
| A task page would get more than three or four entries | The area page. Keep a link to it on the task page |

Write each failure as its own entry:

```markdown
### <Short description of the symptom, for example "Backup Pod stays Pending"> {#<stable-anchor>}

**Symptom:** <What the reader sees: an error message, a Pod state, a status.>

**Cause:** <Why it happens.>

**Recovers by itself:** <Yes, and when, or No.>

**Risk to data:** <None, or what can be lost or stop working, and how soon.>

**Fix:**

1. <Step.>
2. <Step.> See [<Page title>](<page>.md) to <what the reader does there>.
```

- Use the symptom as the heading, so readers scanning for their error find it.
- Give every entry a stable anchor. Other pages and alert runbooks link to it, so don't change it later.
- Copy error messages and states exactly as the Operator or Kubernetes shows them.
- Keep "Recovers by itself" and "Risk to data" for failures during operation. For connection failures, replace them with "Which side to fix": the client or the cluster.
- If one symptom has several causes, write one entry per cause, each with its own fix.
- End each troubleshooting section with a link to the central troubleshooting page: "For other issues, see [Troubleshooting](debug.md)."
- Once `debug.md` has a symptom index, add a row for each new entry: what the reader sees, where they see it, and a link to the entry. K8SPG-1242 adds the index.

### How much detail

Include:

- what the user sets, the default, and what happens when they set it
- the effect on running clusters: restarts, failover, downtime
- limits and supported versions
- one complete, working YAML or command example per task

Leave out:

- internal implementation details: function names, controller loops, reconcile internals, Go types
- how the code was designed, unless the reader needs it to decide something
- every edge case. Cover the common path, and the risks that can lose data or cause downtime

Test: if a reader can't act on a sentence or doesn't need it to decide something, remove it.

### Writing style

Percona style first, then the Google developer documentation style guide.

- Address the reader as "you". Use the imperative for steps: "Apply the Custom Resource."
- Use present tense and active voice.
- Call this Operator "the Operator", not "it" or "PGO". Use "PGO" only for the Crunchy Data operator, and keep it in names that contain it, such as environment variables.
- Keep sentences short: one idea per sentence. Put the key point first in headings and paragraphs.
- Avoid parentheses. Reword the content as two or more sentences instead.
- Use plain words. Explain a term the first time you use it. Spell out abbreviations on first use.
- Don't call anything easy, simple or seamless. No marketing words.
- Don't use em dashes. Instead of "above" and "below", write "the following" or link to the section.
- Write "enable", not "allow". Write "Starting with version X.Y.Z" for version notes.
- Use sentence case for headings, with no trailing period.
- Introduce every list with a sentence ending in a colon. Keep lists to two to seven items with parallel grammar.
- Use prose or a table for the same content, never both.
- Write every link so it says what the reader finds and why: "See [Configure TLS](TLS.md) to set up certificates before you enable client authentication", not "See TLS".

### Repository conventions

- Versions: use variables from `docs/variables.yml`, such as `{{ release }}` and `{{ postgresrecommended }}`. Don't hard-code versions that change with releases.
- Admonitions: `!!! note`, `!!! warning` for data loss or downtime, `!!! important` for something the reader must not miss. Use them sparingly.
- New in a release: `!!! admonition "Version added: [X.Y.Z](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RNX.Y.Z.md)"`.
- Text reused on several pages: a snippet in `docs/content/assets/fragments/`, included with `--8<-- "file.txt"`.
- External links end with `:octicons-link-external-16:`.
- A new page needs an entry in the `nav` of `docs/mkdocs-base.yml` under the matching section.

## Step 5. Check accuracy

- Base every option name, default, value and error message on the code in this PR. Copy them exactly.
- Make every YAML example match the Custom Resource schema in `deploy/cr.yaml` and the CRD.
- If you can't confirm a claim from the code, keep it out of the page text. List it as an open question for the developer.
- For PostgreSQL, Patroni or pgBackRest behavior, link to their documentation for the matching version instead of restating it.

## Step 6. Hand over

End with a summary for the developer and the docs reviewer. Add it to the pull request description under a **Documentation** heading:

- **Personas and journey stage** the change serves
- **Behavior change:** what worked differently before, and what existing users must do on upgrade
- **Files changed,** and for each, what changed and why
- **Pages checked and left unchanged,** with the reason
- **Navigation changes and redirects needed,** if any
- **Open questions:** claims you couldn't confirm, decisions for the docs team
- **Release notes line:** one sentence about the user benefit, for the docs team

Then build the docs with `mkdocs build --strict` from `docs/` if the environment allows it, and report the result. Install the requirements first, as [Build the documentation](../CONTRIBUTING-documentation.md#build-the-documentation) describes.

## Don't

- Don't document internal changes that users can't see or act on.
- Don't copy the PR description or code comments into the docs.
- Don't create a page for something that fits on an existing page.
- Don't edit the release notes files in `docs/content/ReleaseNotes/`. The docs team writes them for each release.
- Don't change existing values in `docs/variables.yml`. If the change needs a new value, such as a new component version, add a new variable and say so in your summary.
- Don't restructure, split or merge pages. Propose it in the summary instead.
- Don't add the `docs-publish` label. Docs go live with the next release; the docs team decides on earlier publishing.
- Don't mention that the docs or the change were written with AI.
