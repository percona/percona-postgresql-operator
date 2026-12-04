# Percona Operator for PostgreSQL documentation

[![CC BY 4.0][cc-by-shield]][cc-by]

This directory contains the source files for the [Percona Operator for PostgreSQL documentation](https://docs.percona.com/percona-operator-for-postgresql/index.html). The documentation is written in [Markdown](https://www.markdownguide.org/basic-syntax/) and built into HTML with [MkDocs](https://www.mkdocs.org/) and the Material theme.

## Layout

- `content/` - the documentation pages, images and reusable snippets
- `mkdocs-base.yml`, `mkdocs.yml` - the MkDocs configuration, including the navigation
- `variables.yml` - versions and other values reused across pages
- `_resource/`, `_resourcepdf/` - theme overrides for the website and the PDF
- `requirements.txt` - Python packages needed to build the docs

## Build the docs locally

Run the commands from this directory:

```sh
cd docs
pip install -r requirements.txt
mkdocs serve
```

Open <http://127.0.0.1:8000> to see the site. It reloads as you edit the files.

## How the docs are published

All documentation changes go to the `main` branch, usually in the same pull request as the code they describe. A preview of `main` and of each pull request that changes `docs/` is built automatically.

The published site is built from a production branch created for each release. Fixes to the published docs are cherry-picked from `main` into that branch. A GitHub Action builds the site and opens a pull request against the `publish` branch, and the docs team merges it to publish.

## Contributing

Percona welcomes and encourages community contributions. See the [Documentation Contribution Guide](../CONTRIBUTING-documentation.md) for how to edit, build and preview the docs.

## License

The Percona Operator for PostgreSQL documentation is licensed under a [Creative Commons Attribution 4.0 International License][cc-by]. The Operator code is licensed separately, see the [LICENSE](../LICENSE.md) file at the repository root.

[![CC BY 4.0][cc-by-image]][cc-by]

[cc-by]: http://creativecommons.org/licenses/by/4.0/
[cc-by-image]: https://i.creativecommons.org/l/by/4.0/88x31.png
[cc-by-shield]: https://img.shields.io/badge/License-CC%20BY%204.0-lightgrey.svg
