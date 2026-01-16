# Software Specification

## What Are We Building?

We are building **spec**. Spec is a system which allows users to craft large software specifications which are embedded directly within their projects. Much like git, spec lives within other software projects and adds value to them.

## Why Build Spec

Spec exists to make it easier to create large, complex software systems using natural language. As large language models become more capable, projects can quickly become difficult to reason about: it becomes unclear which features exist, which ideas were abandoned, and what the current state of the system truly is.

Spec is designed to be the **single source of truth** for the current state of a software project.

---

## Project Initialization

You may initialize a new spec project by running:

```bash
spec init
```

This creates a `./.spec` directory. If the directory already exists, `spec init` will fail. To overwrite an existing spec directory, run:

```bash
spec init --force
```

---

## Spec Directory Structure

The `.spec` directory has the following structure:

- `./.spec/new` — raw, newly submitted artifacts  
- `./.spec/pending` — artifacts queued for processing  
- `./.spec/artifact` — processed, sorted artifacts  
- `./.spec/filters` — available filters  


---

## What Are Artifacts?

An **artifact** is a Markdown file. It is user-authored text intended to add value to the software specification. Artifacts are designed to be readable by humans while also providing high‑quality context for large language models operating on the project.

### Artifact Description Header

Every artifact **must begin** with a short, human‑readable description enclosed in a triple‑dash block at the very top of the file:

```md
---
This artifact describes how project initialization works, including directory layout and safety guarantees.
---
```

Rules:

- The description block **must be the first content in the file**
- It must contain **only a concise summary of the artifact**
- It is used for **overview, browsing, and sorting**
- The remainder of the file contains the full artifact content

Artifacts **without** a description block are considered incomplete and may be updated during sorting.

Artifacts are **not immutable**. They may be revisited, edited, and reprocessed as the system evolves.

---

## Common Built‑In Filters (NEW)

Spec ships with a set of **practical, opinionated default filters** that cover the most common workflows users will encounter when building large software specifications. These filters live in `./.spec/filters` and may be enabled, disabled, edited, or extended by users.

Filters are applied **in order** and are expected to be deterministic.

### Default Filters

1. **normalize_markdown.md**  
   Ensures consistent Markdown formatting:
   - Normalizes heading levels
   - Fixes inconsistent list indentation
   - Ensures blank lines around headings and code blocks

2. **ensure_description_header.md**  
   Guarantees that a valid description block exists:
   - Creates one if missing
   - Refines it if vague or overly long
   - Ensures it remains concise and human‑readable

3. **remove_redundant_content.md**  
   Detects and removes duplicated paragraphs or repeated explanations within a single artifact.

4. **clarify_ambiguous_language.md**  
   Rewrites vague or ambiguous statements:
   - Replaces “it”, “this”, or “that” with explicit references
   - Clarifies undefined terms where possible

5. **extract_decisions.md**  
   Identifies concrete decisions embedded in prose and rewrites them into clear declarative statements (e.g., “The system must…”, “The UI shall…”).

6. **separate_requirements_and_notes.md**  
   Splits mixed content into clearer sections:
   - Requirements
   - Constraints
   - Notes / Commentary

7. **flag_open_questions.md**  
   Detects unresolved questions and marks them explicitly, ensuring they are not mistaken for finalized decisions.

8. **align_with_existing_spec.md**  
   Cross‑references existing artifacts:
   - Flags contradictions
   - Suggests alignment with existing terminology and concepts

9. **suggest_better_filenames.md**  
   Proposes a descriptive `snake_case` filename based on the artifact’s true content.

10. **summarize_for_browser.md**  
    Refines the description header specifically for browsing:
    - Optimizes for scannability
    - Avoids implementation detail leakage
    - Focuses on intent and scope

These defaults are designed to be immediately useful without configuration. Advanced users may add project‑specific filters or remove defaults they do not want.

---

## The "New" Directory

The `new` directory stores artifacts exactly as the user submits them. These artifacts have **not** been modified by a large language model or model context protocol server.

Artifacts are saved sequentially and named as follows:

```
./.spec/new/000001.md
./.spec/new/000002.md
...
```

Artifacts in `new` may be reviewed, edited, and associated with filters via the UI before being pushed into the pending queue.

---

## The "Pending" Directory

The `pending` directory acts as a **FIFO queue**. Artifacts placed here are processed one at a time, sequentially. No parallel processing is allowed.

Each artifact in `pending` contains a filter header at the top:

```md
---
/absolute/path/to/filter1.md
/absolute/path/to/filter2.md
---
```

The artifact description block must appear **after** the filter header.

Once all filters are applied, the artifact is moved into the artifact directory.

Artifacts may enter the pending directory either from:

- `./.spec/new`
- `./.spec/artifact` (when reprocessing existing artifacts)

---

## The "Artifacts" Directory

The `artifact` directory contains fully processed artifacts. This directory may contain nested subdirectories. The structure is determined by the system during the final sorting phase and reflects the conceptual organization of the specification.

Artifacts in this directory are considered **stable**, but not final.

### Artifact Naming Requirements

Artifacts stored in `./.spec/artifact` **must not** be named sequentially.

Instead, every file written into `./.spec/artifact` must use a **descriptive snake_case name** that reflects the content inside the file.

---

## Concurrency and Safety

Artifacts are processed **strictly one at a time**. No artifact may be skipped.

---

## Artifact Deletion

Artifacts in `./.spec/artifact` can be deleted directly from the web UI. When viewing an artifact, users may choose to delete it if it is no longer needed.

### Deletion Behavior

- Deletion is permanent and cannot be undone
- Only artifacts in `./.spec/artifact` can be deleted from the UI
- Artifacts in `./.spec/new` and `./.spec/pending` must be deleted manually from the filesystem
- Deleting an artifact does not affect other artifacts in the specification

### How to Delete

1. Navigate to the artifact view page
2. Click the "Delete" button
3. Confirm the deletion when prompted
4. The artifact will be removed from the filesystem and the UI

---

## Artifact Lifecycle Summary

### Initial Creation

1. User submits text on `/`
2. Artifact saved to `./.spec/new`
3. User applies filters
4. Artifact moves to `./.spec/pending`
5. Filters applied
6. Description ensured
7. Artifact sorted into `./.spec/artifact`

### Reprocessing Flow

1. User selects artifact
2. Edits content or filters
3. Artifact copied into `./.spec/pending`
4. Filters applied
5. Description updated if needed
6. Artifact re‑sorted
