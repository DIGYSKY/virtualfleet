const hub = "docker.io";
const hubNames = ["hub.docker.com", "index.docker.io", "registry-1.docker.io", "registry.hub.docker.com"];

/** The registry that an image comes from, as the server reads it (internal/instance/registry.go). */
export function registryOf(image: string) {
  const host = image.includes("/") ? image.slice(0, image.indexOf("/")).toLowerCase() : "";
  return !/[.:]|^localhost$/.test(host) || hubNames.includes(host) ? hub : host;
}
