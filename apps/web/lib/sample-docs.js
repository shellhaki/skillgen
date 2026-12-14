// Sample docs fallback: used only when docs/ is unavailable at build time
// (e.g. a standalone web checkout). Clearly labeled in the UI.
export const SAMPLE_PAGES = [
  {
    slug: 'getting-started',
    title: 'Getting started (sample)',
    body: `# Getting started (sample)

This is sample content: the docs source of truth (\`docs/\`) was not
available when this site was built.

Skillgen reads a codebase once and turns it into an agent skill. Skills
live in a registry, stay fresh through diff-only regeneration, and reach
agents as tiny stubs that fetch the latest version on demand.

## The three paths

- **Use a skill.** Install a stub with \`hstack add meta/react\`.
- **Generate a skill.** Submit a generation job from the dashboard.
- **Browse and manage.** List public skills and follow job status.
`,
  },
  {
    slug: 'concepts',
    title: 'Concepts (sample)',
    body: `# Concepts (sample)

Sample content. Key ideas:

- A **skill** is a versioned bundle: \`SKILL.md\` plus references.
- The **registry** stores metadata and serves versioned files.
- A **stub** is the tiny installed pointer that fetches the live skill.
- The **runner** generates skills in one sandbox per job.
`,
  },
];
