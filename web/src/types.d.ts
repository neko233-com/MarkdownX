// Shared structural types for the reader modules.

// Resolves an authored asset path to a runtime URL. The optional `link`
// member resolves chapter/PDF links through the same book context.
export type ImageResolver = ((src: string) => string) & { link?: (href: string) => string };
