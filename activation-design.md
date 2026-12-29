# Methodology Activation

## Purpose

Allow people to author, share and adopt their own ways of
working with AI agents.

A methodology describes how to prepare a project for a particular
way of working. Its author determines the resulting experience.

UseMine provides the capabilities to perform that preparation.

## Domain

### Instructions

Reusable Markdown documents containing knowledge, guidance,
rules or preferences.

An instruction can be installed and used independently of
any methodology.

### Methodologies

Author-defined workflows that prepare projects using instructions
and other resources.

Any directory containing a `methodology.yaml` file defines a
methodology.

The author controls its location, organization and content.

A methodology may reference resources elsewhere in its library.

### Actions

Built-in capabilities provided by UseMine.

Authors compose actions into workflows. UseMine controls their
implementation, permissions and execution.

### Templates

Author-provided text files used to generate project artifacts.

The proposed naming convention is `<name>.template.<extension>`.

## Authoring

Use GitHub Actions as the reference for workflow syntax and
authoring conventions.

Adopt familiar concepts incrementally, according to demonstrated
needs.

The initial workflow supports named steps, built-in actions
and action inputs.

### Example

```text
development/
└── owner-involved/
    ├── methodology.yaml
    ├── AGENTS.template.md
    ├── common-rules.md
    ├── manager-rules.md
    ├── executor-rules.md
    ├── safe-work.md
    └── task-prompt-guide.md
```

```yaml
name: Owner Involved

description: >
  A development methodology where the owner stays involved
  in decisions, a manager coordinates the work, and executors
  implement individual tasks.

steps:
  - name: Install instructions
    uses: usemine/install
    with:
      instructions: |
        ./common-rules.md
        ./manager-rules.md
        ./executor-rules.md
        ./safe-work.md
        ./task-prompt-guide.md

  - name: Generate project instructions
    uses: usemine/generate
    with:
      source: ./AGENTS.template.md
      target: AGENTS.md
```

The choice of AGENTS.md belongs to this methodology's author.
UseMine does not prescribe an AI client or entry point.

## Contexts

Expose information that becomes available during activation
through predefined contexts.

Initial candidates:

- `${{ usemine.directory }}`
- `${{ methodology.directory }}`

Resolve directory references during generation so that resulting
artifacts contain usable paths relative to their destination.

Context substitution should remain independent of the document
format.

The initial implementation needs no general-purpose expression
language.

## Discovery

Preserve independent instruction discovery and installation.

```sh
usemine search <repository>
```

Provide methodology discovery through the activation experience.

```sh
usemine activate <repository>
```

Reuse existing browser components, navigation, previews,
visual conventions and contextual progress.

Support methodologies from local and remote sources through
the same authoring model.

## Activation

Activation prepares a project according to the selected methodology.

Use Terraform's planning experience as a design reference.

Before making changes, UseMine presents an overview of the
proposed operations and allows the user to inspect their contents.

The user must be able to understand what will change before
authorizing execution.

### Execution Lifecycle

1. Resolve the methodology and its resources.
2. Validate the workflow and action inputs.
3. Prepare the proposed changes.
4. Detect conflicts and simulate applicable operations.
5. Present the activation plan.
6. Obtain user confirmation.
7. Revalidate the relevant project state.
8. Record the information required for recovery.
9. Apply the approved changes.
10. Record the resulting activation state.

Actions must support planning before execution.

Progress should reflect the workflow's named steps.

## Deactivation

Deactivation reverses the effects of a recorded activation.

Instruction uninstallation remains an independent operation.

UseMine must distinguish between resources that existed before
activation and resources introduced by activation.

Before reversing changes, compare the current project state
with the expected state recorded during activation.

Identify resources that have been modified, removed or replaced
since activation.

Present a reversal plan and expose discrepancies for review.

Never silently discard subsequent user changes.

Deactivation follows the same validation, planning, confirmation
and recovery principles as activation.

## Consistency and Recovery

Activation and deactivation should provide transactional behavior
from the user's perspective.

Prepare and validate changes before applying them.

A successful dry run cannot guarantee successful execution.
The design must account for failures during application and
interrupted operations.

Preserve sufficient information to recover the previous state.

An incomplete operation must remain detectable and recoverable.

## Ownership and Tracking

Track enough information to determine:

- Which methodology was activated.
- Which revision and resources were used.
- Which instructions were already installed.
- Which resources were introduced by activation.
- Which artifacts were generated or changed.
- What state is expected after activation.
- Whether subsequent changes have occurred.

Preserve compatibility with instruction-level tracking.

Authors must remain free to publish changes without adopting
a required versioning or release system.

## Trust and Safety

Activation is an informed operation.

UseMine validates the workflow, resource references, supported
operations and filesystem boundaries.

Users retain responsibility for deciding whether they trust
a methodology and its contents.

Provide access to the content and proposed changes before
activation.

The initial action set must not allow arbitrary code execution,
shell commands or externally supplied executable actions.

Generated instructions may influence the behavior of AI agents
and must be reviewable before being applied.

## Context Efficiency

Activation should operate deterministically without requiring
an AI model.

Allow authors to minimize recurring context consumption through
explicit paths, role-specific instructions and progressive
disclosure.

Avoid requiring agents to rediscover information that UseMine
can resolve during activation.

## Open Design Questions

- How should implicitly installed instructions be treated during
  deactivation?
- How should existing project artifacts be handled?
- How should templates be distinguished from independently
  installable instructions?
- How should activation state coexist with existing installation
  tracking?
- How should methodology updates affect active projects?
- What recovery guarantees can be provided across supported
  filesystems and operating systems?