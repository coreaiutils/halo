import { defineConfig } from "blume";

export default defineConfig({
  title: "halo",
  description:
    "Documentation for halo: keep canonical AI context (AGENTS.md / .agents) out of your repository while Claude Code, Codex, and any CLI agent still see it through an in-process FUSE union mount.",
  content: {
    root: ".",
  },
  github: {
    owner: "alexrios",
    repo: "halo",
    branch: "master",
    dir: "docs",
  },
  deployment: {
    base: "/halo",
    site: "https://alexrios.github.io/halo",
  },
});
