const BUILD_ARG_NAME_RE = /^[A-Za-z_][A-Za-z0-9_]*$/;

export function formatBuildArgs(args?: Record<string, string>) {
  return Object.entries(args ?? {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => `${key}=${value}`)
    .join("\n");
}

export function parseBuildArgs(text: string) {
  const args: Record<string, string> = {};
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const eq = line.indexOf("=");
    if (eq <= 0) {
      throw new Error(`构建参数格式错误：${line}`);
    }
    const key = line.slice(0, eq).trim();
    const value = line.slice(eq + 1).trim();
    if (!BUILD_ARG_NAME_RE.test(key)) {
      throw new Error(`构建参数名无效：${key}`);
    }
    args[key] = value;
  }
  return args;
}

export function buildArgCount(args?: Record<string, string>) {
  return Object.keys(args ?? {}).length;
}
