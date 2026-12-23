## Agents

- Whenever a change in the API, environment, startup behavior or if new services to the repository are added, update the README

## Pull requests

- When a change can be seen in action, publish the PR with a short video of the interaction so reviewers can verify it without running the app.
- Never commit verification videos to the git history. Upload them to the PR (or a PR comment) and keep them outside the repository. For Playwright recordings, `E2E_VIDEO=true` writes videos to `test-results/`, which is already ignored by git.
- Verification videos must not start with blank/white loading frames or show error banners/console errors. Warm the dev server before recording, mock every API call the page makes (including AppShell queries such as `/api/events` and `/api/auth/me`), trim any leading blank frames from the recording, and check the first frame before uploading.

## Plans

- Make the plan extremely concise. Sacrifice grammar for the sake of concision.

- At the end of each plan, give me a list of unanswered questions to answer, if any.


## Build, Test, and Development Commands

- `pnpm run dev:all`: run the Vite dev and backend server. Do not run this command as there is another dev server going already
- `pnpm run build`: Make a production build, don't run this command

See [`docs/agents.md`](./docs/agents.md) for documentation sync rules when changing the API or env.