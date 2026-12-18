// Types for the vendored KaTeX bundle at web/js/katex.mjs.
declare const katex: {
  renderToString(tex: string, options?: Record<string, unknown>): string;
};
export default katex;
