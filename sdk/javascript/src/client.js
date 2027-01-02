// Written by "make generate" from api/openapi.yaml. Do not edit.
import { Core, segment } from "./core.js";

export class Client extends Core {
  getAccess(options = {}) {
    return this.json("GET", `/access`, { signal: options.signal });
  }

  getSession(options = {}) {
    return this.json("GET", `/session`, { signal: options.signal });
  }

  listAccounts(options = {}) {
    return this.json("GET", `/accounts`, { signal: options.signal });
  }

  createAccount(body, options = {}) {
    return this.json("POST", `/accounts`, { body, signal: options.signal });
  }

  planCreateAccount(body, options = {}) {
    return this.json("POST", `/accounts`, { body, query: { dry_run: true }, signal: options.signal });
  }

  changeAccount(name, body, options = {}) {
    return this.json("PATCH", `/accounts/${segment(name)}`, { body, signal: options.signal });
  }

  planChangeAccount(name, body, options = {}) {
    return this.json("PATCH", `/accounts/${segment(name)}`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteAccount(name, options = {}) {
    return this.json("DELETE", `/accounts/${segment(name)}`, { signal: options.signal });
  }

  planDeleteAccount(name, options = {}) {
    return this.json("DELETE", `/accounts/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  inviteAgain(name, options = {}) {
    return this.json("POST", `/accounts/${segment(name)}/invitation`, { signal: options.signal });
  }

  planInviteAgain(name, options = {}) {
    return this.json("POST", `/accounts/${segment(name)}/invitation`, { query: { dry_run: true }, signal: options.signal });
  }

  listTokens(options = {}) {
    return this.json("GET", `/tokens`, { signal: options.signal });
  }

  createToken(body, options = {}) {
    return this.json("POST", `/tokens`, { body, signal: options.signal });
  }

  planCreateToken(body, options = {}) {
    return this.json("POST", `/tokens`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteToken(name, options = {}) {
    return this.json("DELETE", `/tokens/${segment(name)}`, { signal: options.signal });
  }

  planDeleteToken(name, options = {}) {
    return this.json("DELETE", `/tokens/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  listApprovals(options = {}) {
    return this.json("GET", `/approvals`, { query: { status: options.status }, signal: options.signal });
  }

  getApproval(id, options = {}) {
    return this.json("GET", `/approvals/${segment(id)}`, { query: { wait: options.wait }, signal: options.signal });
  }

  acceptApproval(id, options = {}) {
    return this.json("POST", `/approvals/${segment(id)}/accept`, { signal: options.signal });
  }

  refuseApproval(id, body, options = {}) {
    return this.json("POST", `/approvals/${segment(id)}/refuse`, { body, signal: options.signal });
  }

  listAudit(options = {}) {
    return this.json("GET", `/audit`, { query: { q: options.q, action: options.action, actor: options.actor, actor_kind: options.actor_kind, result: options.result, before: options.before, limit: options.limit }, signal: options.signal });
  }

  getNode(options = {}) {
    return this.json("GET", `/node`, { signal: options.signal });
  }

  getLoad(options = {}) {
    return this.json("GET", `/load`, { signal: options.signal });
  }

  getNodeHistory(options = {}) {
    return this.json("GET", `/node/history`, { query: { period: options.period, until: options.until }, signal: options.signal });
  }

  getStorageHistory(options = {}) {
    return this.json("GET", `/storage/history`, { query: { name: options.name, period: options.period, until: options.until }, signal: options.signal });
  }

  listInstances(options = {}) {
    return this.json("GET", `/instances`, { query: { type: options.type, group: options.group, ownership: options.ownership }, signal: options.signal });
  }

  createInstance(body, options = {}) {
    return this.json("POST", `/instances`, { body, signal: options.signal });
  }

  planCreateInstance(body, options = {}) {
    return this.json("POST", `/instances`, { body, query: { dry_run: true }, signal: options.signal });
  }

  getInstance(name, options = {}) {
    return this.json("GET", `/instances/${segment(name)}`, { query: { type: options.type }, signal: options.signal });
  }

  deleteInstance(name, options = {}) {
    return this.json("DELETE", `/instances/${segment(name)}`, { query: { type: options.type, keep_volumes: options.keep_volumes, forget: options.forget }, signal: options.signal });
  }

  planDeleteInstance(name, options = {}) {
    return this.json("DELETE", `/instances/${segment(name)}`, { query: { dry_run: true, type: options.type, keep_volumes: options.keep_volumes, forget: options.forget }, signal: options.signal });
  }

  changeInstance(name, body, options = {}) {
    return this.json("PATCH", `/instances/${segment(name)}`, { body, query: { type: options.type, restart: options.restart, timeout: options.timeout }, signal: options.signal });
  }

  planChangeInstance(name, body, options = {}) {
    return this.json("PATCH", `/instances/${segment(name)}`, { body, query: { dry_run: true, type: options.type, restart: options.restart, timeout: options.timeout }, signal: options.signal });
  }

  cloneInstance(name, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/clone`, { body, query: { type: options.type }, signal: options.signal });
  }

  planCloneInstance(name, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/clone`, { body, query: { dry_run: true, type: options.type }, signal: options.signal });
  }

  resolveDrift(name, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/drift`, { body, query: { type: options.type }, signal: options.signal });
  }

  planResolveDrift(name, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/drift`, { body, query: { dry_run: true, type: options.type }, signal: options.signal });
  }

  startInstance(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/start`, { query: { type: options.type }, signal: options.signal });
  }

  planStartInstance(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/start`, { query: { dry_run: true, type: options.type }, signal: options.signal });
  }

  stopInstance(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/stop`, { query: { type: options.type, timeout: options.timeout }, signal: options.signal });
  }

  planStopInstance(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/stop`, { query: { dry_run: true, type: options.type, timeout: options.timeout }, signal: options.signal });
  }

  restartInstance(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/restart`, { query: { type: options.type, timeout: options.timeout }, signal: options.signal });
  }

  planRestartInstance(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/restart`, { query: { dry_run: true, type: options.type, timeout: options.timeout }, signal: options.signal });
  }

  getSetupScript(name, options = {}) {
    return this.text("GET", `/instances/${segment(name)}/setup`, { signal: options.signal });
  }

  getInstanceHistory(name, options = {}) {
    return this.json("GET", `/instances/${segment(name)}/history`, { query: { type: options.type, period: options.period, until: options.until }, signal: options.signal });
  }

  getLogs(name, options = {}) {
    return this.json("GET", `/instances/${segment(name)}/logs`, { query: { type: options.type, tail: options.tail }, signal: options.signal });
  }

  followLogs(name, options = {}) {
    return this.stream("GET", `/instances/${segment(name)}/logs`, { query: { follow: true, type: options.type, tail: options.tail }, signal: options.signal });
  }

  getScaling(name, options = {}) {
    return this.json("GET", `/instances/${segment(name)}/scaling`, { signal: options.signal });
  }

  scale(name, body, options = {}) {
    return this.json("PUT", `/instances/${segment(name)}/scaling`, { body, signal: options.signal });
  }

  planScale(name, body, options = {}) {
    return this.json("PUT", `/instances/${segment(name)}/scaling`, { body, query: { dry_run: true }, signal: options.signal });
  }

  listEntrypoints(options = {}) {
    return this.json("GET", `/entrypoints`, { signal: options.signal });
  }

  createEntrypoint(body, options = {}) {
    return this.json("POST", `/entrypoints`, { body, signal: options.signal });
  }

  planCreateEntrypoint(body, options = {}) {
    return this.json("POST", `/entrypoints`, { body, query: { dry_run: true }, signal: options.signal });
  }

  checkEntrypoint(body, options = {}) {
    return this.json("POST", `/entrypoints/check`, { body, query: { entrypoint: options.entrypoint }, signal: options.signal });
  }

  getEntrypoint(name, options = {}) {
    return this.json("GET", `/entrypoints/${segment(name)}`, { signal: options.signal });
  }

  changeEntrypoint(name, body, options = {}) {
    return this.json("PATCH", `/entrypoints/${segment(name)}`, { body, signal: options.signal });
  }

  planChangeEntrypoint(name, body, options = {}) {
    return this.json("PATCH", `/entrypoints/${segment(name)}`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteEntrypoint(name, options = {}) {
    return this.json("DELETE", `/entrypoints/${segment(name)}`, { signal: options.signal });
  }

  planDeleteEntrypoint(name, options = {}) {
    return this.json("DELETE", `/entrypoints/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  renewCertificate(name, options = {}) {
    return this.json("POST", `/entrypoints/${segment(name)}/certificate`, { signal: options.signal });
  }

  getEntrypointHistory(name, options = {}) {
    return this.json("GET", `/entrypoints/${segment(name)}/history`, { query: { period: options.period, until: options.until }, signal: options.signal });
  }

  getEntrypointVisits(name, options = {}) {
    return this.json("GET", `/entrypoints/${segment(name)}/visits`, { query: { period: options.period }, signal: options.signal });
  }

  eraseEntrypointVisits(name, options = {}) {
    return this.json("DELETE", `/entrypoints/${segment(name)}/visits`, { signal: options.signal });
  }

  planEraseEntrypointVisits(name, options = {}) {
    return this.json("DELETE", `/entrypoints/${segment(name)}/visits`, { query: { dry_run: true }, signal: options.signal });
  }

  getEntrypointVisitor(name, visitor, options = {}) {
    return this.json("GET", `/entrypoints/${segment(name)}/visits/${segment(visitor)}`, { query: { period: options.period }, signal: options.signal });
  }

  pauseInstance(name, instance, options = {}) {
    return this.json("PUT", `/entrypoints/${segment(name)}/instances/${segment(instance)}/paused`, { signal: options.signal });
  }

  resumeInstance(name, instance, options = {}) {
    return this.json("DELETE", `/entrypoints/${segment(name)}/instances/${segment(instance)}/paused`, { signal: options.signal });
  }

  listOperations(options = {}) {
    return this.json("GET", `/operations`, { query: { limit: options.limit }, signal: options.signal });
  }

  getOperation(id, options = {}) {
    return this.json("GET", `/operations/${segment(id)}`, { query: { wait: options.wait }, signal: options.signal });
  }

  checkAdoption(body, options = {}) {
    return this.json("POST", `/adoptions/check`, { body, signal: options.signal });
  }

  listAdoptions(options = {}) {
    return this.json("GET", `/adoptions`, { signal: options.signal });
  }

  adoptInstances(body, options = {}) {
    return this.json("POST", `/adoptions`, { body, signal: options.signal });
  }

  getAdoption(id, options = {}) {
    return this.json("GET", `/adoptions/${segment(id)}`, { signal: options.signal });
  }

  retryAdoption(id, options = {}) {
    return this.json("POST", `/adoptions/${segment(id)}/retry`, { signal: options.signal });
  }

  undoAdoption(id, options = {}) {
    return this.json("POST", `/adoptions/${segment(id)}/undo`, { signal: options.signal });
  }

  listNetworks(options = {}) {
    return this.json("GET", `/networks`, { signal: options.signal });
  }

  createNetwork(body, options = {}) {
    return this.json("POST", `/networks`, { body, signal: options.signal });
  }

  planCreateNetwork(body, options = {}) {
    return this.json("POST", `/networks`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteNetwork(name, options = {}) {
    return this.json("DELETE", `/networks/${segment(name)}`, { query: { type: options.type }, signal: options.signal });
  }

  planDeleteNetwork(name, options = {}) {
    return this.json("DELETE", `/networks/${segment(name)}`, { query: { dry_run: true, type: options.type }, signal: options.signal });
  }

  getFirewall(options = {}) {
    return this.json("GET", `/firewall`, { signal: options.signal });
  }

  changeFirewall(body, options = {}) {
    return this.json("PUT", `/firewall`, { body, signal: options.signal });
  }

  checkFirewall(body, options = {}) {
    return this.json("POST", `/firewall/check`, { body, signal: options.signal });
  }

  keepFirewall(body, options = {}) {
    return this.json("POST", `/firewall/keep`, { body, signal: options.signal });
  }

  undoFirewall(body, options = {}) {
    return this.json("POST", `/firewall/undo`, { body, signal: options.signal });
  }

  translateFirewall(options = {}) {
    return this.json("GET", `/firewall/translation`, { query: { driver: options.driver }, signal: options.signal });
  }

  getFirewallLog(options = {}) {
    return this.json("GET", `/firewall/log`, { signal: options.signal });
  }

  listBridges(options = {}) {
    return this.json("GET", `/bridges`, { signal: options.signal });
  }

  createBridge(body, options = {}) {
    return this.json("POST", `/bridges`, { body, signal: options.signal });
  }

  planCreateBridge(body, options = {}) {
    return this.json("POST", `/bridges`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteBridge(name, options = {}) {
    return this.json("DELETE", `/bridges/${segment(name)}`, { signal: options.signal });
  }

  planDeleteBridge(name, options = {}) {
    return this.json("DELETE", `/bridges/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  keepBridge(name, options = {}) {
    return this.json("POST", `/bridges/${segment(name)}/keep`, { signal: options.signal });
  }

  undoBridge(name, options = {}) {
    return this.json("POST", `/bridges/${segment(name)}/undo`, { signal: options.signal });
  }

  listVolumes(options = {}) {
    return this.json("GET", `/volumes`, { signal: options.signal });
  }

  createVolume(body, options = {}) {
    return this.json("POST", `/volumes`, { body, signal: options.signal });
  }

  planCreateVolume(body, options = {}) {
    return this.json("POST", `/volumes`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteVolume(name, options = {}) {
    return this.json("DELETE", `/volumes/${segment(name)}`, { query: { pool: options.pool }, signal: options.signal });
  }

  planDeleteVolume(name, options = {}) {
    return this.json("DELETE", `/volumes/${segment(name)}`, { query: { dry_run: true, pool: options.pool }, signal: options.signal });
  }

  listPools(options = {}) {
    return this.json("GET", `/pools`, { signal: options.signal });
  }

  createPool(body, options = {}) {
    return this.json("POST", `/pools`, { body, signal: options.signal });
  }

  planCreatePool(body, options = {}) {
    return this.json("POST", `/pools`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deletePool(name, options = {}) {
    return this.json("DELETE", `/pools/${segment(name)}`, { signal: options.signal });
  }

  planDeletePool(name, options = {}) {
    return this.json("DELETE", `/pools/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  listStoredImages(options = {}) {
    return this.json("GET", `/stored-images`, { signal: options.signal });
  }

  fetchImage(body, options = {}) {
    return this.json("POST", `/stored-images`, { body, signal: options.signal });
  }

  deleteImage(options = {}) {
    return this.json("DELETE", `/stored-images`, { query: { type: options.type, id: options.id }, signal: options.signal });
  }

  planDeleteImage(options = {}) {
    return this.json("DELETE", `/stored-images`, { query: { dry_run: true, type: options.type, id: options.id }, signal: options.signal });
  }

  updateImage(body, options = {}) {
    return this.json("POST", `/stored-images/update`, { body, signal: options.signal });
  }

  planUpdateImage(body, options = {}) {
    return this.json("POST", `/stored-images/update`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteOldImages(options = {}) {
    return this.json("DELETE", `/stored-images/old`, { signal: options.signal });
  }

  planDeleteOldImages(options = {}) {
    return this.json("DELETE", `/stored-images/old`, { query: { dry_run: true }, signal: options.signal });
  }

  listBuildCache(options = {}) {
    return this.json("GET", `/build-cache`, { signal: options.signal });
  }

  clearBuildCache(options = {}) {
    return this.json("DELETE", `/build-cache`, { query: { project: options.project, all: options.all }, signal: options.signal });
  }

  planClearBuildCache(options = {}) {
    return this.json("DELETE", `/build-cache`, { query: { dry_run: true, project: options.project, all: options.all }, signal: options.signal });
  }

  listRegistries(options = {}) {
    return this.json("GET", `/registries`, { signal: options.signal });
  }

  setRegistry(name, body, options = {}) {
    return this.json("PUT", `/registries/${segment(name)}`, { body, signal: options.signal });
  }

  deleteRegistry(name, options = {}) {
    return this.json("DELETE", `/registries/${segment(name)}`, { signal: options.signal });
  }

  planDeleteRegistry(name, options = {}) {
    return this.json("DELETE", `/registries/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  listGroups(options = {}) {
    return this.json("GET", `/groups`, { signal: options.signal });
  }

  createGroup(body, options = {}) {
    return this.json("POST", `/groups`, { body, signal: options.signal });
  }

  getGroup(name, options = {}) {
    return this.json("GET", `/groups/${segment(name)}`, { signal: options.signal });
  }

  changeGroup(name, body, options = {}) {
    return this.json("PATCH", `/groups/${segment(name)}`, { body, query: { restart: options.restart, timeout: options.timeout }, signal: options.signal });
  }

  planChangeGroup(name, body, options = {}) {
    return this.json("PATCH", `/groups/${segment(name)}`, { body, query: { dry_run: true, restart: options.restart, timeout: options.timeout }, signal: options.signal });
  }

  deleteGroup(name, options = {}) {
    return this.json("DELETE", `/groups/${segment(name)}`, { signal: options.signal });
  }

  copyGroup(name, body, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/copy`, { body, signal: options.signal });
  }

  planCopyGroup(name, body, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/copy`, { body, query: { dry_run: true }, signal: options.signal });
  }

  startGroup(name, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/start`, { signal: options.signal });
  }

  planStartGroup(name, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/start`, { query: { dry_run: true }, signal: options.signal });
  }

  stopGroup(name, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/stop`, { query: { timeout: options.timeout }, signal: options.signal });
  }

  planStopGroup(name, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/stop`, { query: { dry_run: true, timeout: options.timeout }, signal: options.signal });
  }

  restartGroup(name, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/restart`, { query: { timeout: options.timeout }, signal: options.signal });
  }

  planRestartGroup(name, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/restart`, { query: { dry_run: true, timeout: options.timeout }, signal: options.signal });
  }

  listSecrets(options = {}) {
    return this.json("GET", `/secrets`, { query: { group: options.group }, signal: options.signal });
  }

  createSecret(name, body, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/secrets`, { body, signal: options.signal });
  }

  getSecret(name, secret, options = {}) {
    return this.json("GET", `/groups/${segment(name)}/secrets/${segment(secret)}`, { signal: options.signal });
  }

  changeSecret(name, secret, body, options = {}) {
    return this.json("PATCH", `/groups/${segment(name)}/secrets/${segment(secret)}`, { body, signal: options.signal });
  }

  deleteSecret(name, secret, options = {}) {
    return this.json("DELETE", `/groups/${segment(name)}/secrets/${segment(secret)}`, { signal: options.signal });
  }

  readSecret(name, secret, options = {}) {
    return this.json("GET", `/groups/${segment(name)}/secrets/${segment(secret)}/value`, { signal: options.signal });
  }

  relaunchSecret(name, secret, body, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/secrets/${segment(secret)}/relaunch`, { body, query: { restart: options.restart, timeout: options.timeout }, signal: options.signal });
  }

  planRelaunchSecret(name, secret, body, options = {}) {
    return this.json("POST", `/groups/${segment(name)}/secrets/${segment(secret)}/relaunch`, { body, query: { dry_run: true, restart: options.restart, timeout: options.timeout }, signal: options.signal });
  }

  listScripts(options = {}) {
    return this.json("GET", `/scripts`, { signal: options.signal });
  }

  setScript(name, body, options = {}) {
    return this.json("PUT", `/scripts/${segment(name)}`, { body, signal: options.signal });
  }

  deleteScript(name, options = {}) {
    return this.json("DELETE", `/scripts/${segment(name)}`, { signal: options.signal });
  }

  planDeleteScript(name, options = {}) {
    return this.json("DELETE", `/scripts/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  retryScripts(name, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/scripts/retry`, { signal: options.signal });
  }

  getScriptLog(name, number, options = {}) {
    return this.json("GET", `/instances/${segment(name)}/scripts/${segment(number)}/log`, { signal: options.signal });
  }

  followScriptLog(name, number, options = {}) {
    return this.stream("GET", `/instances/${segment(name)}/scripts/${segment(number)}/log`, { query: { follow: true }, signal: options.signal });
  }

  listRoutines(options = {}) {
    return this.json("GET", `/routines`, { signal: options.signal });
  }

  getRoutine(name, options = {}) {
    return this.json("GET", `/routines/${segment(name)}`, { signal: options.signal });
  }

  setRoutine(name, body, options = {}) {
    return this.json("PUT", `/routines/${segment(name)}`, { body, signal: options.signal });
  }

  deleteRoutine(name, options = {}) {
    return this.json("DELETE", `/routines/${segment(name)}`, { signal: options.signal });
  }

  planDeleteRoutine(name, options = {}) {
    return this.json("DELETE", `/routines/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  runRoutine(name, options = {}) {
    return this.json("POST", `/routines/${segment(name)}/run`, { signal: options.signal });
  }

  listExecutions(name, options = {}) {
    return this.json("GET", `/routines/${segment(name)}/executions`, { signal: options.signal });
  }

  cancelExecution(name, number, options = {}) {
    return this.json("POST", `/routines/${segment(name)}/executions/${segment(number)}/cancel`, { signal: options.signal });
  }

  getExecutionLog(name, number, options = {}) {
    return this.json("GET", `/routines/${segment(name)}/executions/${segment(number)}/log`, { signal: options.signal });
  }

  followExecutionLog(name, number, options = {}) {
    return this.stream("GET", `/routines/${segment(name)}/executions/${segment(number)}/log`, { query: { follow: true }, signal: options.signal });
  }

  backUpInstance(name, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/backups`, { body, signal: options.signal });
  }

  listSnapshots(options = {}) {
    return this.json("GET", `/snapshots`, { query: { instance: options.instance }, signal: options.signal });
  }

  addSnapshot(name, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/snapshots`, { body, signal: options.signal });
  }

  deleteSnapshot(name, snapshot, options = {}) {
    return this.json("DELETE", `/instances/${segment(name)}/snapshots/${segment(snapshot)}`, { signal: options.signal });
  }

  planDeleteSnapshot(name, snapshot, options = {}) {
    return this.json("DELETE", `/instances/${segment(name)}/snapshots/${segment(snapshot)}`, { query: { dry_run: true }, signal: options.signal });
  }

  revertSnapshot(name, snapshot, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/snapshots/${segment(snapshot)}/revert`, { body, signal: options.signal });
  }

  planRevertSnapshot(name, snapshot, body, options = {}) {
    return this.json("POST", `/instances/${segment(name)}/snapshots/${segment(snapshot)}/revert`, { body, query: { dry_run: true }, signal: options.signal });
  }

  listBackups(options = {}) {
    return this.json("GET", `/backups`, { query: { instance: options.instance, destination: options.destination, schedule: options.schedule }, signal: options.signal });
  }

  getBackup(id, options = {}) {
    return this.json("GET", `/backups/${segment(id)}`, { signal: options.signal });
  }

  deleteBackup(id, options = {}) {
    return this.json("DELETE", `/backups/${segment(id)}`, { signal: options.signal });
  }

  planDeleteBackup(id, options = {}) {
    return this.json("DELETE", `/backups/${segment(id)}`, { query: { dry_run: true }, signal: options.signal });
  }

  restoreBackup(id, body, options = {}) {
    return this.json("POST", `/backups/${segment(id)}/restore`, { body, signal: options.signal });
  }

  planRestoreBackup(id, body, options = {}) {
    return this.json("POST", `/backups/${segment(id)}/restore`, { body, query: { dry_run: true }, signal: options.signal });
  }

  downloadBackupExport(id, options = {}) {
    return this.bytes("GET", `/backups/${segment(id)}/export`, { signal: options.signal });
  }

  listBackupFiles(id, options = {}) {
    return this.json("GET", `/backups/${segment(id)}/files`, { query: { path: options.path }, signal: options.signal });
  }

  readBackupFiles(id, options = {}) {
    return this.json("POST", `/backups/${segment(id)}/files`, { signal: options.signal });
  }

  downloadBackupFile(id, options = {}) {
    return this.bytes("GET", `/backups/${segment(id)}/files/content`, { query: { path: options.path }, signal: options.signal });
  }

  checkBackup(id, options = {}) {
    return this.json("POST", `/backups/${segment(id)}/check`, { signal: options.signal });
  }

  listBackupDestinations(options = {}) {
    return this.json("GET", `/backup-destinations`, { signal: options.signal });
  }

  addBackupDestination(name, body, options = {}) {
    return this.json("PUT", `/backup-destinations/${segment(name)}`, { body, signal: options.signal });
  }

  deleteBackupDestination(name, options = {}) {
    return this.json("DELETE", `/backup-destinations/${segment(name)}`, { signal: options.signal });
  }

  planDeleteBackupDestination(name, options = {}) {
    return this.json("DELETE", `/backup-destinations/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  scanBackupDestination(name, options = {}) {
    return this.json("POST", `/backup-destinations/${segment(name)}/scan`, { signal: options.signal });
  }

  listBackupSchedules(options = {}) {
    return this.json("GET", `/backup-schedules`, { signal: options.signal });
  }

  setBackupSchedule(name, body, options = {}) {
    return this.json("PUT", `/backup-schedules/${segment(name)}`, { body, signal: options.signal });
  }

  deleteBackupSchedule(name, options = {}) {
    return this.json("DELETE", `/backup-schedules/${segment(name)}`, { signal: options.signal });
  }

  planDeleteBackupSchedule(name, options = {}) {
    return this.json("DELETE", `/backup-schedules/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  runBackupSchedule(name, options = {}) {
    return this.json("POST", `/backup-schedules/${segment(name)}/run`, { signal: options.signal });
  }

  takeBackupKey(options = {}) {
    return this.json("POST", `/backup-key`, { signal: options.signal });
  }

  downloadState(options = {}) {
    return this.bytes("GET", `/state`, { signal: options.signal });
  }

  backUpState(body, options = {}) {
    return this.json("POST", `/state`, { body, signal: options.signal });
  }

  listProjects(options = {}) {
    return this.json("GET", `/projects`, { signal: options.signal });
  }

  createProject(body, options = {}) {
    return this.json("POST", `/projects`, { body, signal: options.signal });
  }

  getProject(name, options = {}) {
    return this.json("GET", `/projects/${segment(name)}`, { signal: options.signal });
  }

  changeProject(name, body, options = {}) {
    return this.json("PATCH", `/projects/${segment(name)}`, { body, signal: options.signal });
  }

  deleteProject(name, options = {}) {
    return this.json("DELETE", `/projects/${segment(name)}`, { signal: options.signal });
  }

  createApp(name, body, options = {}) {
    return this.json("POST", `/projects/${segment(name)}/apps`, { body, signal: options.signal });
  }

  installApp(name, body, options = {}) {
    return this.json("POST", `/projects/${segment(name)}/installations`, { body, signal: options.signal });
  }

  listCatalog(options = {}) {
    return this.json("GET", `/catalog`, { signal: options.signal });
  }

  listChannels(options = {}) {
    return this.json("GET", `/channels`, { signal: options.signal });
  }

  setChannel(name, body, options = {}) {
    return this.json("PUT", `/channels/${segment(name)}`, { body, signal: options.signal });
  }

  deleteChannel(name, options = {}) {
    return this.json("DELETE", `/channels/${segment(name)}`, { signal: options.signal });
  }

  planDeleteChannel(name, options = {}) {
    return this.json("DELETE", `/channels/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  testChannel(name, options = {}) {
    return this.json("POST", `/channels/${segment(name)}/test`, { signal: options.signal });
  }

  listForges(options = {}) {
    return this.json("GET", `/forges`, { signal: options.signal });
  }

  setForge(name, body, options = {}) {
    return this.json("PUT", `/forges/${segment(name)}`, { body, signal: options.signal });
  }

  deleteForge(name, options = {}) {
    return this.json("DELETE", `/forges/${segment(name)}`, { signal: options.signal });
  }

  planDeleteForge(name, options = {}) {
    return this.json("DELETE", `/forges/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  listRepositories(name, options = {}) {
    return this.json("GET", `/forges/${segment(name)}/repositories`, { query: { search: options.search }, signal: options.signal });
  }

  listDNSAccesses(options = {}) {
    return this.json("GET", `/dns-accesses`, { signal: options.signal });
  }

  setDNSAccess(name, body, options = {}) {
    return this.json("PUT", `/dns-accesses/${segment(name)}`, { body, signal: options.signal });
  }

  deleteDNSAccess(name, options = {}) {
    return this.json("DELETE", `/dns-accesses/${segment(name)}`, { signal: options.signal });
  }

  planDeleteDNSAccess(name, options = {}) {
    return this.json("DELETE", `/dns-accesses/${segment(name)}`, { query: { dry_run: true }, signal: options.signal });
  }

  listOpenedDomains(name, options = {}) {
    return this.json("GET", `/dns-accesses/${segment(name)}/domains`, { signal: options.signal });
  }

  listDomains(options = {}) {
    return this.json("GET", `/domains`, { signal: options.signal });
  }

  setDomain(domain, body, options = {}) {
    return this.json("PUT", `/domains/${segment(domain)}`, { body, signal: options.signal });
  }

  deleteDomain(domain, options = {}) {
    return this.json("DELETE", `/domains/${segment(domain)}`, { query: { forget: options.forget }, signal: options.signal });
  }

  planDeleteDomain(domain, options = {}) {
    return this.json("DELETE", `/domains/${segment(domain)}`, { query: { dry_run: true, forget: options.forget }, signal: options.signal });
  }

  listSubdomains(options = {}) {
    return this.json("GET", `/subdomains`, { signal: options.signal });
  }

  setSubdomain(host, body, options = {}) {
    return this.json("PUT", `/subdomains/${segment(host)}`, { body, signal: options.signal });
  }

  planSetSubdomain(host, body, options = {}) {
    return this.json("PUT", `/subdomains/${segment(host)}`, { body, query: { dry_run: true }, signal: options.signal });
  }

  deleteSubdomain(host, options = {}) {
    return this.json("DELETE", `/subdomains/${segment(host)}`, { signal: options.signal });
  }

  planDeleteSubdomain(host, options = {}) {
    return this.json("DELETE", `/subdomains/${segment(host)}`, { query: { dry_run: true }, signal: options.signal });
  }

  repairSubdomain(host, options = {}) {
    return this.json("POST", `/subdomains/${segment(host)}/repair`, { signal: options.signal });
  }

  registerGithubApp(body, options = {}) {
    return this.json("POST", `/github-apps`, { body, signal: options.signal });
  }

  finishGithubApp(body, options = {}) {
    return this.json("POST", `/github-apps/finish`, { body, signal: options.signal });
  }

  checkRepository(body, options = {}) {
    return this.json("POST", `/repositories/check`, { body, signal: options.signal });
  }

  outlineRepository(body, options = {}) {
    return this.json("POST", `/repositories/outline`, { body, signal: options.signal });
  }

  getApp(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}`, { signal: options.signal });
  }

  changeApp(name, body, options = {}) {
    return this.json("PATCH", `/apps/${segment(name)}`, { body, signal: options.signal });
  }

  deleteApp(name, options = {}) {
    return this.json("DELETE", `/apps/${segment(name)}`, { query: { keep_volumes: options.keep_volumes }, signal: options.signal });
  }

  planDeleteApp(name, options = {}) {
    return this.json("DELETE", `/apps/${segment(name)}`, { query: { dry_run: true, keep_volumes: options.keep_volumes }, signal: options.signal });
  }

  getHook(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/hook`, { signal: options.signal });
  }

  deployApp(name, body, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/deploy`, { body, signal: options.signal });
  }

  answerSuggestions(name, body, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/suggestions`, { body, signal: options.signal });
  }

  getPreviews(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/previews`, { signal: options.signal });
  }

  changePreviews(name, body, options = {}) {
    return this.json("PATCH", `/apps/${segment(name)}/previews`, { body, signal: options.signal });
  }

  createPreview(name, body, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/previews`, { body, signal: options.signal });
  }

  startPreview(name, preview, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/previews/${segment(preview)}`, { query: { fresh: options.fresh }, signal: options.signal });
  }

  deletePreview(name, preview, options = {}) {
    return this.json("DELETE", `/apps/${segment(name)}/previews/${segment(preview)}`, { signal: options.signal });
  }

  getPreviewsPassword(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/previews-password`, { signal: options.signal });
  }

  setPreviewsPassword(name, body, options = {}) {
    return this.json("PUT", `/apps/${segment(name)}/previews-password`, { body, signal: options.signal });
  }

  updateApp(name, body, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/update`, { body, signal: options.signal });
  }

  getAppAccess(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/access`, { signal: options.signal });
  }

  listDatabaseUsers(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/database/users`, { signal: options.signal });
  }

  createDatabaseUser(name, body, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/database/users`, { body, signal: options.signal });
  }

  changeDatabaseUser(name, user, body, options = {}) {
    return this.json("PATCH", `/apps/${segment(name)}/database/users/${segment(user)}`, { body, signal: options.signal });
  }

  deleteDatabaseUser(name, user, options = {}) {
    return this.json("DELETE", `/apps/${segment(name)}/database/users/${segment(user)}`, { query: { give_to: options.give_to }, signal: options.signal });
  }

  renewDatabasePassword(name, user, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/database/users/${segment(user)}/password`, { signal: options.signal });
  }

  createDatabaseRole(name, body, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/database/roles`, { body, signal: options.signal });
  }

  changeDatabaseRole(name, user, body, options = {}) {
    return this.json("PATCH", `/apps/${segment(name)}/database/roles/${segment(user)}`, { body, signal: options.signal });
  }

  deleteDatabaseRole(name, user, options = {}) {
    return this.json("DELETE", `/apps/${segment(name)}/database/roles/${segment(user)}`, { query: { give_to: options.give_to }, signal: options.signal });
  }

  listReleases(name, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/releases`, { signal: options.signal });
  }

  restoreRelease(name, number, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/releases/${segment(number)}/restore`, { signal: options.signal });
  }

  cancelRelease(name, number, options = {}) {
    return this.json("POST", `/apps/${segment(name)}/releases/${segment(number)}/cancel`, { signal: options.signal });
  }

  getReleaseLog(name, number, options = {}) {
    return this.json("GET", `/apps/${segment(name)}/releases/${segment(number)}/log`, { signal: options.signal });
  }

  followReleaseLog(name, number, options = {}) {
    return this.stream("GET", `/apps/${segment(name)}/releases/${segment(number)}/log`, { query: { follow: true }, signal: options.signal });
  }

  checkImages(options = {}) {
    return this.json("POST", `/stored-images/check`, { signal: options.signal });
  }

  listImages(options = {}) {
    return this.json("GET", `/images`, { query: { type: options.type, q: options.q }, signal: options.signal });
  }

  listAlerts(options = {}) {
    return this.json("GET", `/alerts`, { signal: options.signal });
  }

  hideAlert(id, options = {}) {
    return this.json("PUT", `/alerts/${segment(id)}/seen`, { signal: options.signal });
  }

  showAlert(id, options = {}) {
    return this.json("DELETE", `/alerts/${segment(id)}/seen`, { signal: options.signal });
  }

  getSettings(options = {}) {
    return this.json("GET", `/settings`, { signal: options.signal });
  }

  changeSettings(body, options = {}) {
    return this.json("PATCH", `/settings`, { body, signal: options.signal });
  }

  getSecurity(options = {}) {
    return this.json("GET", `/security`, { signal: options.signal });
  }

  acceptRisk(id, body, options = {}) {
    return this.json("PUT", `/security/points/${segment(id)}/acceptance`, { body, signal: options.signal });
  }

  reopenRisk(id, options = {}) {
    return this.json("DELETE", `/security/points/${segment(id)}/acceptance`, { signal: options.signal });
  }

  getUpdates(options = {}) {
    return this.json("GET", `/updates`, { signal: options.signal });
  }

  checkUpdates(options = {}) {
    return this.json("POST", `/updates/check`, { signal: options.signal });
  }

  installUpdate(body, options = {}) {
    return this.json("POST", `/updates/install`, { body, signal: options.signal });
  }

  planInstallUpdate(body, options = {}) {
    return this.json("POST", `/updates/install`, { body, query: { dry_run: true }, signal: options.signal });
  }

  getSharing(options = {}) {
    return this.json("GET", `/sharing`, { signal: options.signal });
  }

  changeSharing(body, options = {}) {
    return this.json("PATCH", `/sharing`, { body, signal: options.signal });
  }

  draftReport(options = {}) {
    return this.json("GET", `/report`, { signal: options.signal });
  }

  sendReport(body, options = {}) {
    return this.json("POST", `/report`, { body, signal: options.signal });
  }

  streamEvents(options = {}) {
    return this.stream("GET", `/events`, { signal: options.signal });
  }
}
