import http from "node:http";
import https from "node:https";

/** The server refused a request. `code` is stable and made for programs. */
export class ApiError extends Error {
  constructor(status, body) {
    super(body.message || `the server answered ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code ?? "";
    this.details = body.details ?? {};
  }
}

/** An operation ended on a failure. */
export class OperationFailed extends Error {
  constructor(operation) {
    super(operation.error || `the operation ${operation.id} failed`);
    this.name = "OperationFailed";
    this.operation = operation;
  }
}

export function segment(value) {
  if (value === undefined || value === null || value === "") throw new TypeError("a name is missing");
  return encodeURIComponent(value);
}

export class Core {
  #base;
  #token;
  #ca;
  #timeout;

  constructor({ url, token, ca, timeout = 90_000 }) {
    this.#base = new URL(`${url.replace(/\/+$/, "")}/api/v1`);
    this.#token = token;
    this.#ca = ca;
    this.#timeout = timeout;
  }

  /** Waits until an operation ends, and gives its final state. */
  async wait(operation, options = {}) {
    let current = operation;
    while (current.status !== "succeeded") {
      if (current.status === "failed") throw new OperationFailed(current);
      current = await this.getOperation(current.id, { wait: 30, signal: options.signal });
    }
    return current;
  }

  async json(verb, path, options) {
    const text = await this.text(verb, path, options);
    return text === "" ? undefined : JSON.parse(text);
  }

  async text(verb, path, options) {
    return (await this.bytes(verb, path, options)).toString("utf8");
  }

  async bytes(verb, path, options) {
    return read(await this.#send(verb, path, options));
  }

  // The request leaves now, not when the first item is read.
  stream(verb, path, options) {
    const sent = this.#send(verb, path, { ...options, accept: "text/event-stream" });
    sent.catch(() => {}); // the first item tells it
    return events(sent);
  }

  async #send(verb, path, { body, query = {}, signal, accept = "application/json" }) {
    const url = new URL(this.#base.href + path);
    for (const [name, value] of Object.entries(query)) {
      for (const item of Array.isArray(value) ? value : [value]) {
        if (item !== undefined && item !== null) url.searchParams.append(name, String(item));
      }
    }
    const headers = { Accept: accept, "User-Agent": "virtualfleet-sdk-javascript" };
    if (this.#token) headers.Authorization = `Bearer ${this.#token}`;
    const payload = body === undefined || body === null ? undefined : Buffer.from(JSON.stringify(body));
    if (payload) {
      headers["Content-Type"] = "application/json";
      headers["Content-Length"] = payload.length;
    }
    const response = await new Promise((resolve, reject) => {
      const secure = url.protocol === "https:";
      const request = (secure ? https : http).request(url, { method: verb, headers, signal, ...(secure && { ca: this.#ca }) }, resolve);
      // Without a byte for so long, the server is gone: it sends some every 15 seconds.
      request.setTimeout(this.#timeout, () => request.destroy(new Error("the server does not answer")));
      request.on("error", reject);
      request.end(payload);
    });
    if (response.statusCode >= 200 && response.statusCode < 300) return response;
    const text = (await read(response)).toString("utf8");
    let problem = {};
    try {
      problem = JSON.parse(text) ?? {};
    } catch {
      // Not from VirtualFleet: a relay in front of it, for example.
    }
    throw new ApiError(response.statusCode, problem);
  }
}

async function read(response) {
  const chunks = [];
  for await (const chunk of response) chunks.push(chunk);
  return Buffer.concat(chunks);
}

async function* events(sent) {
  const response = await sent;
  response.setEncoding("utf8");
  let rest = "";
  let kind = "";
  let data = [];
  try {
    for await (const chunk of response) {
      const lines = (rest + chunk).split("\n");
      rest = lines.pop();
      for (const line of lines) {
        if (line === "") {
          if (kind === "end") return;
          if (data.length > 0) yield JSON.parse(data.join("\n"));
          kind = "";
          data = [];
        } else if (line.startsWith("event:")) {
          kind = line.slice(6).trim();
        } else if (line.startsWith("data:")) {
          data.push(line.slice(5).trimStart());
        }
      }
    }
  } finally {
    response.destroy();
  }
}
