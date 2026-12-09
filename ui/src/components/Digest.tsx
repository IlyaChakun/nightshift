import type { ReactNode } from "react";

// The digest is written for chat: *bold*, _italic_, `code`, <url|label>, "•" bullets and "---" rules. It is shown
// as sentences, lists and short links.
const token =
  /\*([^*\n]+)\*|<(https?:\/\/[^|>\s]+)(?:\|([^>]+))?>|(https?:\/\/[^\s<>)]+)|(?<!\w)_(?!_)((?:[^_\n]|_(?=[^\W_])){1,500})_(?!\w)|`([^`\n]+)`/g;

function host(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

function inline(line: string): ReactNode[] {
  const out: ReactNode[] = [];
  let last = 0;
  let n = 0;
  for (const m of line.matchAll(token)) {
    if (m.index > last) out.push(line.slice(last, m.index));
    const url = m[2] ?? m[4];
    if (m[1] !== undefined) out.push(<strong key={n++}>{m[1]}</strong>);
    else if (url)
      out.push(
        <a key={n++} href={url} target="_blank" rel="noreferrer noopener">
          {m[3] ?? host(url)}
        </a>,
      );
    else if (m[5] !== undefined)
      out.push(<em key={n++}>{inline(m[5])}</em>); // a link inside stays a link
    else if (m[6] !== undefined) out.push(<code key={n++}>{m[6]}</code>);
    last = m.index + m[0].length;
  }
  if (last < line.length) out.push(line.slice(last));
  return out;
}

/** The chat text of a digest as paragraphs and lists. */
export function Digest({ text }: { text: string }) {
  const blocks: ReactNode[] = [];
  let items: ReactNode[] = [];
  const flush = () => {
    if (items.length > 0) blocks.push(<ul key={`l${blocks.length}`}>{items}</ul>);
    items = [];
  };
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (line === "" || /^-{3,}$/.test(line)) {
      flush();
      continue;
    }
    const bullet = /^[•\-*]\s+(.*)$/.exec(line);
    if (bullet) items.push(<li key={`i${items.length}-${blocks.length}`}>{inline(bullet[1] ?? "")}</li>);
    else {
      flush();
      blocks.push(<p key={`p${blocks.length}`}>{inline(line)}</p>);
    }
  }
  flush();
  return <div className="digest">{blocks}</div>;
}
