import type { Messages } from "@/i18n/i18n";

type Causes = Messages["causes"];

/** What the engines, the registries and the network say when something fails, and what it means. The first that fits wins. */
const known: [RegExp, (say: Causes, found: string) => string][] = [
  [/no space left on device|no room left/i, (say) => say.noSpace],
  [/not enough memory|cannot allocate memory|out of memory/i, (say) => say.noMemory],
  [/:(\d+)\b.*(?:port is already allocated|address already in use)/i, (say, port) => say.portTaken(port)],
  [/port is already allocated|address already in use/i, (say) => say.portTaken("")],
  [/toomanyrequests|rate limit/i, (say) => say.tooManyPulls],
  [/pull image.*(?:access denied|unauthorized|authentication required|denied:)/i, (say) => say.privateImage],
  [/manifest unknown|manifest for .* not found|no such image|pull image.*not found/i, (say) => say.noImage],
  [/executable file not found/i, (say) => say.noCommand],
  [/lookup ([^\s:]+).*(?:no such host|name resolution|server misbehaving)/i, (say, host) => say.noHost(host)],
  [/no such host/i, (say) => say.noHost("")],
  [/connection refused/i, (say) => say.refused],
  [/no route to host|network is unreachable/i, (say) => say.unreachable],
  [/i\/o timeout|deadline exceeded|timed out|no answer in time/i, (say) => say.tooLong],
  [/ended with (?:the )?code (\d+)/i, (say, code) => say.exitCode(code)],
];

/** Why something failed, in the language of the person. A cause that is not known stays as it came. */
export function causeText(t: Messages, error: string): string {
  for (const [pattern, say] of known) {
    const found = pattern.exec(error);
    if (found) return say(t.causes, found[1] ?? "");
  }
  return error;
}
