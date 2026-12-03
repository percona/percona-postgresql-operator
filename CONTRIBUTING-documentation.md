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

5. Edit the pages in `docs/content/`. [Build the documentation](#build-the-documentation) to check how your changes look.
6. Commit your changes, mentioning the Jira issue in the commit message, if any, and push them:

    ```sh
    git add docs/
    git commit -m "K8SPG-372 Fixed ..."
    git push -u origin K8SPG-372-fix-feature-X
    ```

7. Open a pull request against the `main` branch on GitHub.
8. Address the reviewers' feedback, if any. When your contribution is accepted, the pull request is merged into `main`.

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
- `mkdocs-base.yml`: the base configuration, including the navigation
- `mkdocs.yml`: the configuration for the Material theme build
- `variables.yml`: versions and other values reused across pages
- `main.py`: macros used in the pages
- `_resource/`: Material theme templates with our customizations
- `_resourcepdf/`: Material theme templates with our customizations for the PDF build
- `requirements.txt`: Python packages needed to build the docs
- `scripts/`: scripts used by the publishing workflows
- `site/`: the build output, not committed

The file `content/references/crd.md` is a legacy CRD reference maintained with the Operator code. It's excluded from the documentation build.

## After your pull request is merged

Once your pull request is merged, you are an official Percona Community Contributor. Welcome to the community!
