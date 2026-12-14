// Fails when a Go file in api/ or tools/ is not gofmt-formatted. The check used a shell
// substitution, which cmd.exe (npm's script shell on Windows) never expands.
import { execFileSync } from 'node:child_process';

for (const cwd of ['api', 'tools']) {
  const unformatted = execFileSync('gofmt', ['-l', '.'], { cwd, encoding: 'utf8' }).trim();
  if (unformatted !== '') {
    console.error(`gofmt would change (${cwd}):\n${unformatted}`);
    process.exit(1);
  }
}
