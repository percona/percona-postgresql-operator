---
title: <Verb and object, the same text as the H1, for example "Configure scheduled backups">
description: <One sentence about what the reader can do on this page. Under 160 characters.>
keywords: [<term>, <term>, <term>]
---

<!--
PAGE TEMPLATE for the Percona Operator for PostgreSQL documentation.

How to use it:
1. Copy this file to docs/content/<page-name>.md. Use lowercase words joined by hyphens.
2. Fill in the planning block. It decides the frontmatter, "Before you start", "How it works", "Next steps" and "See also".
3. Replace every <placeholder>. Delete the sections your page type doesn't use. "Sections by page type" at the end of this file lists them.
4. Delete all HTML comments, including this one, before you open the pull request. Keep the frontmatter at the very top of the file, or MkDocs ignores it.
5. Add the page to the nav in docs/mkdocs-base.yml, under the section that matches the journey stage.

Writing rules: "Write the documentation" in CONTRIBUTING-documentation.md. Coding agents also follow docs/AGENTS.md.
-->

<!--
PLANNING BLOCK. Answer these before you write. Keep the answers in the pull request description, not on the page.

Page type:      how-to | reference | explanation | tutorial
Journey stage:  Evaluate | Get started | Configure | Operate | Upgrade | Troubleshoot | Look up
Personas:       platform engineer | DBA | SRE | app developer | evaluator. Pick one or two.

Where the reader comes from:  <page the reader most likely read before this one>
Where the reader goes next:   <the one logical next task>
Concept page:                 <explanation page for the idea behind this task, if one exists>
Pages that state the same facts:  <pages to link to instead of repeating them>

Rules that keep the reader's journey and mental model intact:
- Self-contained: the page works for a reader who lands on it from search. State every prerequisite here. Don't assume the previous page was read.
- One home per fact: if another page already explains something, link to it with context instead of repeating it.
- One concept, one home: introduce a concept on its explanation page. Here, give at most a short summary and link there.
- Keep the reader's map: use the same names for the Operator, Custom Resource options and components as the rest of the docs.
-->


# <Verb and object, for example "Configure scheduled backups">

<!-- Only for a feature added in a release: -->
!!! admonition "Version added: [<X.Y.Z>](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN<X.Y.Z>.md)"

<!-- INTRODUCTION. Two or three sentences:
1. What the reader can do with this page.
2. When they need it, or why it matters.
3. Optional: what they get at the end. -->

<!-- WHY USE. Optional, for a new feature. What the reader gains and when the feature is the right choice. -->

## Why use <feature>

<What you gain.> <When this feature is the right choice, and when another option fits better.>

<!-- HOW IT WORKS. Optional, for a new feature or a how-to page that needs the mental model.
Two to four sentences: what the Operator does for the reader, what the reader does, and what changes in the cluster.
For the full concept, link to the explanation page instead of explaining it again. -->

## How <feature> works

<What the Operator does and what you do.> <What changes in the cluster, for example which Pods restart.> For how <feature> fits into the Operator, see [<Concept page title>](<concept-page>.md).

<!-- LIMITATIONS. Optional, for a new feature. Unsupported setups, things that stay manual, known restrictions. -->

## Limitations

* <Limitation.>

<!-- BEFORE YOU START. Every prerequisite, each with a reason and a contextual link.
Typical: Operator version, a running cluster, storage, permissions, a feature that must be set up first. -->

## Before you start

Make sure that:

* <Prerequisite>. See [<Page title>](<page>.md) to <what the reader does there>.
* <Prerequisite>, because <reason>.
* The Operator version is <X.Y.Z> or later.

<!-- MAIN CONTENT. Task: numbered steps under an imperative heading. Reference: tables.
One action per step. Each command in its own code block, followed by its expected output.
Use variables from docs/variables.yml for versions. If a step causes restarts, failover or downtime, say so before the step in a warning. -->

## <Do the task, for example "Configure the backup schedule">

1. <Action.>

    ```bash
    kubectl <command> -n <namespace>
    ```

    ??? example "Expected output"

        ``` {.text .no-copy}
        <output>
        ```

2. <Action, with a complete working example.>

    !!! warning

        <What can cause data loss, downtime or a restart, and how to avoid it.>

    ```yaml
    spec:
      <option>: <value>
    ```

3. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n <namespace>
    ```

<!-- VERIFY. How the reader confirms that the task worked: a command and the output that shows success. -->

## Verify

<Check what proves success.>

```bash
kubectl get <resource> -n <namespace>
```

??? example "Expected output"

    ``` {.text .no-copy}
    <output that shows success>
    ```

<!-- TROUBLESHOOTING. Only failures that happen while doing the task on this page, caused by its settings.
Failures that happen later, during operation, go to the area's troubleshooting page.
Failures shared by several features go to the shared page in the Troubleshooting section.
More than three or four entries here: move them to the area page and link to it.
One H3 per symptom, with a stable anchor, as a decision tree. One symptom gets one entry, even with several causes:
Symptom: what the reader sees, such as an error message or a Pod state.
Recovers by itself and Risk to data: for failures during operation. For connection failures, use "Which side to fix" instead.
One cause: Cause, then Fix with numbered steps.
Several causes: "Find the cause" with a check, then one branch per cause with its own fix. The second entry shows this form.
Once debug.md has a symptom index, add a row for each entry there. -->

## Troubleshooting

### <Short description of the symptom, for example "Backup Pod stays Pending"> {#<stable-anchor>}

**Symptom:** <What the reader sees.>

**Recovers by itself:** <Yes, and when, or No.>

**Risk to data:** <None, or what can be lost or stop working, and how soon.>

**Cause:** <Why it happens.>

**Fix:**

1. <Step.>
2. <Step.> See [<Page title>](<page>.md) to <what the reader does there>.

### <Symptom with several causes, for example "Restore stays in the Running state"> {#<stable-anchor>}

**Symptom:** <What the reader sees.>

**Recovers by itself:** <Yes, and when, or No.>

**Risk to data:** <None, or what can be lost or stop working, and how soon.>

**Find the cause:** run the following command:

```bash
kubectl <command> -n <namespace>
```

* If the output shows `<X>`, the cause is <Y>. Fix:

    1. <Step.>
    2. <Step.>

* If the output shows `<Z>`, the cause is <W>. Fix:

    1. <Step.> See [<Page title>](<page>.md) to <what the reader does there>.

For other issues, see [Troubleshooting](debug.md).

<!-- NEXT STEPS. Optional. First decide whether it applies: do most readers who finish this page need another task to reach their goal?
If not, for example because the feature now works and nothing else must be set up, delete this section and keep only "See also".
If yes: one sentence of context, then exactly one link to that task, as a button. -->

## Next steps

Now that <what the reader has achieved>, <what to do next and why>:

[<Next task title>](<next-page>.md){.md-button}

<!-- SEE ALSO. Other useful pages. Each link says what the reader finds there and why they'd go. -->

## See also

* [<Page title>](<page>.md) to <what the reader does or learns there>
* [<External page> :octicons-link-external-16:](<https://...>) for <what it explains>

<!--
SECTIONS BY PAGE TYPE

| Section          | How-to   | Reference          | Explanation                  | Tutorial |
|------------------|----------|--------------------|------------------------------|----------|
| Frontmatter      | Yes      | Yes                | Yes                          | Yes      |
| Introduction     | Yes      | Yes                | Yes                          | Yes      |
| Why use          | Optional, for a new feature | No  | Optional                     | No       |
| How it works     | Optional | No                 | Is the page: concept sections, with a diagram when it helps | Optional |
| Limitations      | Optional, for a new feature | Optional | Optional              | No       |
| Before you start | Yes      | Only if needed     | No                           | Yes      |
| Main content     | Steps    | Tables of options, defaults or statuses | Concept sections   | Numbered parts |
| Verify           | Yes      | No                 | No                           | Yes      |
| Troubleshooting  | If task-specific failures exist | No | No                  | If needed |
| Next steps       | Only if most readers need a next task | Only if most readers need a next task | Yes: the task that uses the concept | Yes |
| See also         | Optional | Optional           | Optional                     | Optional |

Release notes don't use this template.
-->
