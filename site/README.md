# docs.colophon.blog

Edit the manual in this directory alongside the implementation. The three historical imports under `manual/.releases/` capture the runnable bilingual example for their original software tags. Subsequent release tags use their own committed manual tree. The `dev` edition follows main.

The workflow builds Colophon from the trusted main checkout with full tag history. It runs `tools/gendocs` to generate the existing reference and guide routes from the binary and repository sources, then deploys the configured Cloudflare Pages project. Only the Pages token is required in the `docs-production` Actions environment. Pull requests render the proposed manual without deploy credentials.

The docs generator copies the canonical theme showcase and its media into the generated site. The documentation workflow checks the rendered showcase at `/showcase/` and the Groups directory at `/groups/` before deployment.
