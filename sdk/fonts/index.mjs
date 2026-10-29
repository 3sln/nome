export function fontURL(name) { return new URL("./fonts/" + encodeURIComponent(name), import.meta.url); }
