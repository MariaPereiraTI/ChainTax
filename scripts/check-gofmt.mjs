// Fails when a Go file in api/ is not gofmt-formatted. The check used a shell
// substitution, which cmd.exe (npm's script shell on Windows) never expands.
import { execFileSync } from 'node:child_process';

const unformatted = execFileSync('gofmt', ['-l', '.'], { cwd: 'api', encoding: 'utf8' }).trim();
if (unformatted !== '') {
  console.error(`gofmt would change:\n${unformatted}`);
  process.exit(1);
}
