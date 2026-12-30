# Security Policy

## Supported versions
Security fixes are made in the latest release.

## Reporting a vulnerability
Please do not describe a vulnerability in a public issue. Report it privately through GitHub: open the repository's **Security** tab and choose **Report a vulnerability**.

If that option is not available, open an issue that only asks for a private way to get in touch, without any details.

Include the output of `orbit version`, your operating system, and the steps to reproduce the problem.

## What to be aware of
`orbit.yaml` contains commands that run with your permissions. After `orbit init`, they run on every commit. Read the file before you run Orbit in a repository you do not trust, as you would a Makefile. Commands that an `orbit.yaml` runs as written are not a vulnerability in Orbit.

A pre-commit hook can be bypassed, so do not rely on it as the only control. Run the same checks in CI.
