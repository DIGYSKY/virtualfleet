import type { Operation } from "./client.js";

export interface ClientOptions {
  /** Where the server is, such as https://fleet.example.org:7443. */
  url: string;
  /** An API token. */
  token: string;
  /** The certificate of the server, in PEM, when the system does not know it. */
  ca?: string | Uint8Array;
  /** How long to wait for the next byte, in milliseconds: 90,000 by default. */
  timeout?: number;
}

export interface RequestOptions {
  signal?: AbortSignal;
}

/** The same fields, where null goes back to the default value. */
export type OrNull<T> = { [K in keyof T]: T[K] | null };

/** The server refused a request. `code` is stable and made for programs. */
export class ApiError extends Error {
  /** The status of the HTTP answer. */
  status: number;
  /** Such as `not_found`. Empty when the answer does not come from VirtualFleet. */
  code: string;
  details: Record<string, string>;
}

/** An operation ended on a failure. */
export class OperationFailed extends Error {
  operation: Operation;
}

export class Core {
  constructor(options: ClientOptions);
  /** Waits until an operation ends, and gives its final state. */
  wait(operation: Operation, options?: RequestOptions): Promise<Operation>;
}
