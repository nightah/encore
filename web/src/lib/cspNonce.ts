/** Reads the per-request nonce the Go server injects into <meta property="csp-nonce">. */
export function readCspNonce(): string | undefined {
  const content = document.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')?.getAttribute("content");
  // Unrendered template placeholder (e.g. `vite dev`) means there is no nonce.
  return content && !content.includes("{{") ? content : undefined;
}
