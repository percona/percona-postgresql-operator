# Contributing to Percona Operator for PostgreSQL documentation

The documentation sources are in the [`docs/`](docs/) directory of this repository. This guide explains how you can contribute to them. For code contributions, see the [Contributing guide](CONTRIBUTING.md). If your code change affects how users install, configure or operate the Operator, update the docs in the same pull request.

By contributing, you agree to the [Percona Community code of conduct](https://github.com/percona/community/blob/main/content/contribute/coc.md).

The documentation is licensed under the [Attribution 4.0 International license (CC BY 4.0)](https://creativecommons.org/licenses/by/4.0/).

## Ways to contribute

### Report a documentation issue

If you've spotted a problem in the docs, such as a typo, a broken link or an inaccurate instruction, and don't want to fix it yourself, let us know:

1. Open the [Jira issue tracker](https://jira.percona.com/projects/K8SPG/issues) and sign in. Create an account if you don't have one.
2. Search whether the issue is already reported.
3. Click the [Create issue](https://perconadev.atlassian.net/secure/CreateIssue.jspa) shortcut. Select **Percona Operator for PostgreSQL** as the project and choose the issue type.
4. Describe the problem in the **Summary**, **Description** and **Affects Version** fields, then click **Create**.

You can also [create a GitHub issue](https://github.com/percona/percona-postgresql-operator/issues/new) in this repository.

### Leave feedback

Click **Rate this page** on any page of the documentation and leave your feedback. If you leave your email, we can reach out with clarifications or updates.

### Edit the documentation yourself

The documentation is written in [Markdown](https://www.markdownguide.org/basic-syntax/) and built with [MkDocs](https://www.mkdocs.org/getting-started/) and the Material theme. You can [edit a page online in GitHub](#edit-a-page-online-in-github) or [edit the documentation locally](#edit-the-documentation-locally).

## Edit a page online in GitHub

1. Click **Edit this page** in the page banner. The source `.md` file of the page opens in the GitHub editor. If you haven't worked with the repository before, GitHub creates a [fork](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/working-with-forks/fork-a-repo) for you.
2. Edit the page. Check your changes on the **Preview** tab.
3. Click **Commit changes**, describe your changes, select **Create a new branch for this commit and start a pull request**, and click **Propose changes**.
4. Review your changes on the next page and click **Create pull request**.

Someone from our team reviews the pull request and merges it.

## Edit the documentation locally

1. [Fork this repository](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/working-with-forks/fork-a-repo) and clone your fork.
2. Go to the `percona-postgresql-operator` directory and add the upstream repository:

    ```sh
    git remote add upstream git@github.com:percona/percona-postgresql-operator.git
    ```

3. Pull the latest changes from upstream. Always do this before you start editing:

    ```sh
    git fetch upstream
    git merge upstream/main
    ```

4. Create a branch for your changes. If there is a Jira issue for your contribution, name the branch `<Jira issue number>-<short description>`, for example:

    ```sh
    git checkout -b K8SPG-372-fix-feature-X
    ```

5. Edit the pages in `docs/content/`, following [Write the documentation](#write-the-documentation). [Build the documentation](#build-the-documentation) to check how your changes look.
6. Commit your changes, mentioning the Jira issue in the commit message, if any, and push them:

    ```sh
    git add docs/
    git commit -m "K8SPG-372 Fixed ..."
    git push -u origin K8SPG-372-fix-feature-X
    ```

7. Open a pull request against the `main` branch on GitHub.
8. Address the reviewers' feedback, if any. When your contribution is accepted, the pull request is merged into `main`.

## Write the documentation

These rules apply to everyone who writes the docs: the docs team, developers, community contributors and coding agents. Coding agents also follow [`docs/AGENTS.md`](docs/AGENTS.md).

### Start a new page from the template

Copy [`docs/templates/page-template.md`](docs/templates/page-template.md) to `docs/content/<page-name>.md` and follow the comments in it. Use lowercase words joined by hyphens for the file name. Add the page to the `nav` in `docs/mkdocs-base.yml`, under the section that matches its [journey stage](#choose-the-page-type-and-journey-stage) and, for Features and User guides, its [feature area](#feature-areas).

### Choose the page type and journey stage

Keep each page one type:

- **How-to:** steps to complete one task. Most pages are how-to pages.
- **Explanation:** how something works and why. Use it when readers need a concept before the task makes sense.
- **Reference:** options, defaults and statuses in tables, such as `operator.md` and `cr-statuses.md`.
- **Tutorial:** a guided first experience. Talk to the docs team before you add one.

Every page also belongs to one journey stage, the point in the reader's work where they need it. The stages match the top-level sections of the `nav` in `docs/mkdocs-base.yml`:

| Journey stage | Navigation section |
|---|---|
| Evaluate, understand | About, Features |
| Get started | Try the Operator, Integrate your application, Installation |
| Configure, operate | User guides |
| Upgrade | Upgrade and version management |
| Troubleshoot | Troubleshooting |
| Look up | Reference |

#### Feature areas

Features and User guides are grouped by the same feature areas. Each area has one overview page under **Features** and its how-to pages in the group of the same name under **User guides**:

- High availability and topology
- Backup and restore
- Disaster recovery
- Scaling and storage
- Security
- Monitoring and observability
- Networking and connection pooling
- PostgreSQL extensions
- Data migration
- Customization and extensibility

A feature description goes on the area's overview page. A task goes under User guides in the same area.

### Follow the page structure

A page has these sections, in this order:

1. **Frontmatter:** `title`, `description` and `keywords`.
2. **Introduction:** what the page covers and when the reader needs it, in two or three sentences. For a new feature, follow it with the optional feature sections: **Why use …**, **How … works** and **Limitations**.
3. **Before you start:** every prerequisite, with a reason and a link.
4. **Main content:** numbered steps for a task, tables for reference content.
5. **Verify:** a command and the expected output that confirm success.
6. **Troubleshooting:** failures specific to this task, as decision-tree entries.
7. **Next steps:** only when most readers of the page have a clear next task. Write one sentence that says what the reader has achieved and why the next task comes next, then one link to that task, as a button. Other useful links go under **See also**.

Reference and explanation pages skip the sections that don't apply, such as Verify. The template lists which sections each page type uses.

Before you add Next steps, ask whether most readers who finish the page need to do something else to reach their goal. After a setup task, the reader is often done: the feature works, and there's nothing they must configure or check next. Then leave out Next steps and put related pages under See also. Add Next steps only when the next task is part of the same goal, such as scheduling backups after you configure the backup storage, or connecting to the cluster after you install it.

The optional feature sections describe a new feature right after the introduction:

- **Why use …:** what the reader gains and when the feature is the right choice.
- **How … works:** what the Operator does, what the reader does and what changes in the cluster, at the level the reader needs to use the feature and predict its behavior.
- **Limitations:** unsupported setups, things that stay manual, and known restrictions.

If these sections serve several task pages or grow long, make them an explanation page and link to it.

### Add frontmatter

Every new page starts with frontmatter:

```yaml
---
title: Configure scheduled backups
description: Set up scheduled PostgreSQL backups with pgBackRest to S3, Google Cloud Storage or Azure Blob Storage.
keywords: [backup, schedule, pgbackrest, s3, gcs, azure]
---
```

- `title`: the same text as the H1 heading.
- `description`: one sentence about what the reader can do on the page, under 160 characters. It becomes the page's HTML meta description, which search engines and link previews show as the page summary. Without it, the build takes the first paragraph of the page instead. The site search doesn't use it.
- `keywords`: 3 to 7 terms that users search for. Nothing reads them yet: the docs team plans to add them to the page as a `keywords` meta tag for external search engines and other tools that index the docs.

The frontmatter must be the first thing in the file. Existing pages get frontmatter in one dedicated change, so don't add it to an existing page you edit for another reason.

### Make the page self-contained

Readers land on a page directly, from search or from an AI assistant. They haven't read the previous page. Write each page so that it works on its own:

- List every prerequisite in "Before you start": Operator version, a running cluster, storage, permissions, a feature that must be set up first. Give each a reason and a link to the page that sets it up.
- Name options by their full path, such as `spec.backups.pgbackrest.repos`, not "the repos section". Say what each placeholder stands for.
- Give complete examples that work after the reader fills in the placeholders. Don't rely on an example from another page.
- State versions explicitly: "Starting with version 3.2.0", not "now" or "in this release".
- Don't write "as described earlier" or "the previous step" about another page.
- Explain a term the first time you use it, or link to the page that explains it.

Self-contained doesn't mean repeating everything. Keep one home per fact: when another page explains a concept or procedure, summarize it in one sentence and link there.

### Write links with context

Every link says what the reader finds and why they'd go there. Write "See [Configure TLS](TLS.md) to set up certificates before you enable client authentication", not "See [TLS](TLS.md)" or "see [here](TLS.md)".

External links end with `:octicons-link-external-16:`.

### Write troubleshooting entries

Readers usually arrive at troubleshooting with a symptom, often long after setup. Put each entry where they look for it, and only in one place:

| Failure | Where the entry goes |
|---|---|
| Happens while doing the task on a page, caused by its settings | The Troubleshooting section of that page |
| Happens later, during operation, in one area such as backups or restore | The troubleshooting page for that area, such as `debug-restore.md` |
| Shared by several features: storage, images, TLS, permissions, connections, installation | The shared troubleshooting page for it in the Troubleshooting section |
| A task page would get more than three or four entries | The area page. Keep a link to it on the task page |

Write one entry per symptom, as a decision tree from the symptom to the fix. When the symptom has one cause, write the cause and the fix:

```markdown
### <Short description of the symptom, for example "Backup Pod stays Pending"> {#<stable-anchor>}

**Symptom:** <What the reader sees: an error message, a Pod state, a status.>

**Recovers by itself:** <Yes, and when, or No.>

**Risk to data:** <None, or what can be lost or stop working, and how soon.>

**Cause:** <Why it happens.>

**Fix:**

1. <Step.>
2. <Step.> See [<Page title>](<page>.md) to <what the reader does there>.
```

When the symptom has several causes, give a check that tells them apart, then one branch per cause:

```markdown
**Find the cause:** run `<command>`.

* If the output shows `<X>`, the cause is <Y>. Fix:

    1. <Step.>
    2. <Step.>

* If the output shows `<Z>`, the cause is <W>. Fix:

    1. <Step.>
```

- Use the symptom as the heading, so readers scanning for their error find it.
- Give every entry a stable anchor. Other pages and alert runbooks link to it, so don't change it later.
- Copy error messages and states exactly as the Operator or Kubernetes shows them.
- Keep "Recovers by itself" and "Risk to data" for failures during operation. For connection failures, replace them with "Which side to fix": the client or the cluster.
- Give one symptom one entry, even when it has several causes. Readers can't tell near-identical headings apart, but they can run a check.
- If the risk or the recovery differs between causes, say so in the branch.
- End each troubleshooting section with "For other issues, see [Troubleshooting](debug.md)."

### Follow the writing style

Follow the [Percona style guide](https://percona-style-guide.onrender.com/) first, then the [Google developer documentation style guide](https://developers.google.com/style):

- Address the reader as "you". Use the imperative for steps: "Apply the Custom Resource."
- Use present tense and active voice.
- Call this Operator "the Operator", not "it" or "PGO". Use "PGO" only for the Crunchy Data operator, and keep it in names that contain it, such as environment variables.
- Keep sentences short: one idea per sentence. Put the key point first in headings and paragraphs.
- Avoid parentheses. Reword the content as two or more sentences instead.
- Use plain words. Spell out abbreviations on first use.
- Don't call anything easy, simple or seamless. Don't use marketing words.
- Don't use em dashes. Instead of "above" and "below", write "the following", "previous" or link to the section.
- Write "enable", not "allow". Write "Starting with version X.Y.Z" for version notes.
- Use sentence case for headings, with no trailing period. Start task headings with a verb.
- Introduce every list with a sentence ending in a colon. Keep lists to two to seven items with parallel grammar.
- Use prose or a table for the same content, never both.

### Use the repository conventions

- **Versions:** use variables from `docs/variables.yml`, such as `{{ release }}` and `{{ postgresrecommended }}`. Don't hard-code versions that change with releases.
- **Admonitions:** `!!! note`, `!!! warning` for data loss or downtime, `!!! important` for something the reader must not miss. Use them sparingly.
- **New in a release:** `!!! admonition "Version added: [X.Y.Z](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RNX.Y.Z.md)"`.
- **Reused text:** put it in a snippet in `docs/content/assets/fragments/` and include it with `--8<-- "file.txt"`.
- **Expected output:** put it in a collapsible block after the command, as the template shows.

## Build the documentation

You need [Python](https://www.python.org/downloads/) 3.11 or later. Run all commands from the `docs` directory:

```sh
cd docs
pip install -r requirements.txt
```

To preview the site while you edit, run:

```sh
mkdocs serve
```

Open <http://127.0.0.1:8000> in your browser. The page reloads as you save your changes.

To build the site once, run `mkdocs build`. The output is in `docs/site/`. Use `mkdocs build --strict` to catch broken links and other warnings, the same way the check on your pull request does.

To get a PDF, open `docs/site/print_page.html` in your browser and save it as PDF.

## When your change goes live

Pull requests to `main` show a preview of the documentation. The changes on `main` describe the upcoming release and are published on [docs.percona.com](https://docs.percona.com/percona-operator-for-postgresql/) together with that release.

If your change fixes the published documentation, for example a broken link or a wrong command, the docs team can publish it earlier. Mention it in the pull request description.

## Repository structure

The `docs` directory contains:

- `content/`: the documentation pages
  - `assets/`: images, reusable code snippets and text fragments, and the PDF cover template
  - `css/`, `js/`, `fonts/`: styles, scripts and fonts
- `templates/page-template.md`: the template for new pages. It is outside `content/`, so it isn't published
- `mkdocs-base.yml`: the base configuration, including the navigation
- `mkdocs.yml`: the configuration for the Material theme build
- `variables.yml`: versions and other values reused across pages
- `main.py`: macros used in the pages
- `_resource/`: Material theme templates with our customizations
- `_resourcepdf/`: Material theme templates with our customizations for the PDF build
- `requirements.txt`: Python packages needed to build the docs
- `site/`: the build output, not committed

The file `content/references/crd.md` is a legacy CRD reference maintained with the Operator code. It's excluded from the documentation build.

## After your pull request is merged

Once your pull request is merged, you are an official Percona Community Contributor. Welcome to the community!
