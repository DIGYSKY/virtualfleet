import createClient, { type FetchResponse, type MaybeOptionalInit } from "openapi-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type Instance = Schemas["Instance"];
export type InstanceDetail = Schemas["InstanceDetail"];
export type InstanceType = Schemas["InstanceType"];
export type InstanceCreate = Schemas["InstanceCreate"];
export type AlertKind = Schemas["AlertKind"];
export type Alert = Schemas["Alert"];
export type Approval = Schemas["Approval"];
export type History = Schemas["History"];
export type InstanceLoad = Schemas["InstanceLoad"];
export type Load = Schemas["Load"];
export type Period = Schemas["HistoryPeriod"];
export type Settings = Schemas["Settings"];
export type Updates = Schemas["Updates"];
export type UpdateAttempt = Schemas["UpdateAttempt"];
export type StorageLoad = Schemas["StorageLoad"];
export type ConsoleMode = Schemas["ConsoleMode"];
export type LogLine = Schemas["LogLine"];
export type Group = Schemas["Group"];
export type Network = Schemas["Network"];
export type NetworkCard = Schemas["NetworkCard"];
export type Bridge = Schemas["Bridge"];
export type BridgeList = Schemas["BridgeList"];
export type NetworkCreate = Schemas["NetworkCreate"];
export type Backup = Schemas["Backup"];
export type Channel = Schemas["Channel"];
export type Snapshot = Schemas["Snapshot"];
export type BackupFile = Schemas["BackupFile"];
export type BackupDestination = Schemas["BackupDestination"];
export type BackupDestinationCreate = Schemas["BackupDestinationCreate"];
export type BackupMode = Schemas["BackupMode"];
export type BackupSchedule = Schemas["BackupSchedule"];
export type BackupScheduleChange = Schemas["BackupScheduleChange"];
export type Weekday = Schemas["Weekday"];
export type Volume = Schemas["Volume"];
export type Pool = Schemas["Pool"];
export type Forge = Schemas["Forge"];
export type Repository = Schemas["Repository"];
export type Trigger = Schemas["Trigger"];
export type Script = Schemas["Script"];
export type Routine = Schemas["Routine"];
export type RoutineChange = Schemas["RoutineChange"];
export type RoutineEvent = Schemas["RoutineEvent"];
export type Execution = Schemas["Execution"];
export type SharedSecret = Schemas["SharedSecret"];
export type ScriptInput = Schemas["ScriptInput"];
export type ScriptRun = Schemas["ScriptRun"];
export type DnsAccess = Schemas["DnsAccess"];
export type DnsAccessChange = Schemas["DnsAccessChange"];
export type Domain = Schemas["Domain"];
export type Subdomain = Schemas["Subdomain"];
export type Registry = Schemas["Registry"];
export type BuildCache = Schemas["BuildCache"];
export type StoredImage = Schemas["StoredImage"];
export type Operation = Schemas["Operation"];
export type Entrypoint = Schemas["Entrypoint"];
export type EntrypointChange = Schemas["EntrypointChange"];
export type Visits = Schemas["Visits"];
export type VisitSpan = Schemas["VisitSpan"];
export type VisitCount = Schemas["VisitCount"];
export type VisitPlace = Schemas["VisitPlace"];
export type Visitor = Schemas["Visitor"];
export type EntrypointInstance = Schemas["EntrypointInstance"];
export type CheckResult = Schemas["CheckResult"];
export type Measure = Schemas["Measure"];
export type Scaling = Schemas["Scaling"];
export type ScalingChange = Schemas["ScalingChange"];
export type ScalingRule = Schemas["ScalingRule"];
export type Role = Schemas["Role"];
export type Actor = Schemas["Actor"];
export type Session = Schemas["Session"];
export type Account = Schemas["Account"];
export type Invitation = Schemas["Invitation"];
export type Token = Schemas["Token"];
export type AuditEntry = Schemas["AuditEntry"];
export type AuditResult = Schemas["AuditResult"];
export type Project = Schemas["Project"];
export type App = Schemas["App"];
export type DatabaseUsers = Schemas["DatabaseUsers"];
export type DatabaseUser = Schemas["DatabaseUsers"]["users"][number];
export type DatabaseProfile = Schemas["DatabaseProfile"];
export type Previews = Schemas["Previews"];
export type PreviewDatabase = Schemas["PreviewDatabase"];
export type PreviewDatabaseChange = Schemas["PreviewDatabaseChange"];
export type PreviewDatabaseMode = Schemas["PreviewDatabaseMode"];
export type PreviewsChange = Schemas["PreviewsChange"];
export type PreviewKind = Schemas["PreviewKind"];
export type PreviewStart = Schemas["PreviewStart"];
export type PreviewTriggersChange = Schemas["PreviewTriggersChange"];
export type PullRequest = Schemas["PullRequest"];
export type CatalogApp = Schemas["CatalogApp"];
export type AppAccess = Schemas["AppAccess"];
export type AppChange = Schemas["AppChange"];
export type Release = Schemas["Release"];
export type OperationAction = Operation["action"];

export type ErrorCode = Schemas["Error"]["code"] | "unreachable";

export class ApiError extends Error {
  constructor(
    readonly code: ErrorCode,
    message = "",
    readonly details: Record<string, string> = {},
  ) {
    super(message);
  }
}

type Method = "get" | "put" | "post" | "delete" | "patch";
type PathWith<M extends Method> = {
  [P in keyof paths]: paths[P] extends Record<M, object> ? P : never;
}[keyof paths];
type Call<M extends Method> = <P extends PathWith<M>, Init = MaybeOptionalInit<paths[P], M>>(
  path: P,
  ...init: undefined extends Init ? [NoInfer<Init>?] : [NoInfer<Init>]
) => Promise<FetchResponse<paths[P][M] & Record<string, unknown>, Init, `${string}/${string}`>>;

/**
 * The server refuses a field that it does not know. The types of openapi-fetch let one
 * through, since they take what is given for the type of the request: these do not.
 */
type Api = {
  GET: Call<"get">;
  PUT: Call<"put">;
  POST: Call<"post">;
  DELETE: Call<"delete">;
  PATCH: Call<"patch">;
};

/** Typed from api/openapi.yaml by `pnpm run api`. The browser adds the session cookie. */
export const api = createClient<paths>({
  baseUrl: "/api/v1",
  fetch: (request) => globalThis.fetch(request),
}) as unknown as Api;

/** Gives the data, or throws an ApiError. */
export async function ask<T>(call: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const answer = await call.catch(() => {
    throw new ApiError("unreachable");
  });
  if (answer.response.ok) return answer.data as T;
  const error = answer.error as Partial<Schemas["Error"]> | undefined;
  throw new ApiError(error?.code ?? "internal", error?.message, error?.details);
}
