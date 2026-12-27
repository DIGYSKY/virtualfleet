import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { useI18n } from "@/i18n/i18n";
import { useToast } from "./Toast";

/** A command to copy. Dark in both themes, like every terminal. */
export function CodeBlock({ code, label }: { code: string; label?: string }) {
  const { t } = useI18n();
  const toast = useToast();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.failure(t.copyFailed);
    }
  };
  return (
    <div className="flex flex-col gap-1.5">
      {label && <div className="font-semibold">{label}</div>}
      <div className="flex items-start gap-2 rounded-md border border-terminal-line bg-terminal py-2 pr-2 pl-3.5 text-terminal-ink">
        <code className="min-w-0 flex-1 whitespace-pre-wrap break-words py-1 font-mono text-xs leading-relaxed">
          {code}
        </code>
        <button
          type="button"
          onClick={copy}
          title={copied ? t.copied : t.copy}
          aria-label={copied ? t.copied : t.copy}
          className="flex size-8 flex-none items-center justify-center rounded-sm text-terminal-muted hover:text-terminal-ink focus-visible:outline-terminal-ink"
        >
          {copied ? <Check aria-hidden size={16} /> : <Copy aria-hidden size={16} />}
        </button>
        <span role="status" className="sr-only">
          {copied ? t.copied : ""}
        </span>
      </div>
    </div>
  );
}
