/**
 * xterm.js writes styles in the page, which the policy of the server refuses
 * (style-src 'self'). These functions turn them into what the policy allows:
 * style sheets and properties made by a script.
 */

/** Runs `make`: the <style> elements that it creates become style sheets. */
export function withStyleSheets<T>(make: () => T): T {
  const create = document.createElement;
  document.createElement = ((name: string, options?: ElementCreationOptions) =>
    name === "style" ? styleSheet() : create.call(document, name, options)) as typeof create;
  try {
    return make();
  } finally {
    document.createElement = create;
  }
}

/** Stands for a <style> element: its text goes to a sheet, which leaves with it. */
function styleSheet() {
  const sheet = new CSSStyleSheet();
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  const element = document.createElementNS("http://www.w3.org/1999/xhtml", "template");
  Object.defineProperty(element, "textContent", { set: (text: string) => sheet.replaceSync(text) });
  element.remove = () => {
    document.adoptedStyleSheets = document.adoptedStyleSheets.filter((s) => s !== sheet);
    Element.prototype.remove.call(element);
  };
  return element;
}

/** The colours of a text are attributes of its <span>. The result is the same. */
export function allowSpanStyles() {
  HTMLSpanElement.prototype.setAttribute = function (name, value) {
    if (name === "style") this.style.cssText = value;
    else Element.prototype.setAttribute.call(this, name, value);
  };
}
