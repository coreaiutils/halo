import { defineConfig } from "blume";

export default defineConfig({
  title: "halo",
  description:
    "Documentation for halo: keep Claude Code, Codex, and Kimi context out of your repository while agents still see it through an in-process FUSE union mount.",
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
