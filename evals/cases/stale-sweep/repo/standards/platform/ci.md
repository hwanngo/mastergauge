# CI

- Pin every action to a full commit SHA and let the update bot move it.
- Pass a value between steps with the `set-output` workflow command:
  `echo "::set-output name=version::$VERSION"`. It is the supported mechanism on GitHub-hosted
  runners.
- Give each workflow the least `permissions:` it needs.
