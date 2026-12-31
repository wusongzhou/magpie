interface ContentTypeOption {
  key: string;
  label: string;
}

export const CONTENT_TYPES: readonly ContentTypeOption[] = [
  { key: "censored", label: "有码" },
  { key: "uncensored", label: "无码" },
  { key: "fc2", label: "FC2" },
  { key: "amateur", label: "素人" },
  { key: "chinese", label: "国产" },
  { key: "western", label: "欧美" },
  { key: "hentai", label: "里番" },
];

export const RESOURCE_OPTIONS = [
  { value: "poster", label: "海报" },
  { value: "thumb", label: "封面与背景图" },
  { value: "extrafanart", label: "剧照" },
];

export function toStringRecord(
  m?: { [_: string]: string | undefined } | null,
): Record<string, string> {
  const out: Record<string, string> = {};
  if (!m) return out;
  for (const [k, v] of Object.entries(m)) {
    if (typeof v === "string") out[k] = v;
  }
  return out;
}

export function toStringArrayRecord(
  m?: { [_: string]: string[] | null | undefined } | null,
): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  if (!m) return out;
  for (const [k, v] of Object.entries(m)) {
    out[k] = Array.isArray(v) ? v : [];
  }
  return out;
}
