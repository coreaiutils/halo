import { defineConfig } from "blume";

export default defineConfig({
  title: "halo",
  description:
    "Keep canonical context outside the repository with native Codex sessions on macOS and Linux.",
  content: {
    root: ".",
  },
  github: {
    owner: "coreaiutils",
    repo: "halo",
    branch: "master",
    dir: "docs",
  },
  deployment: {
    base: "/halo",
    site: "https://coreaiutils.github.io/halo",
  },
});
