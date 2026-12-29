<?php

// Run by test/sdk, which starts the servers: make sdk-check
declare(strict_types=1);

use VirtualFleet\ApiError;
use VirtualFleet\Client;
use VirtualFleet\OperationFailed;

set_time_limit(60);
spl_autoload_register(static function (string $class): void {
    require __DIR__ . '/../src/' . substr($class, strlen('VirtualFleet\\')) . '.php';
});

function equal(mixed $got, mixed $want): void
{
    if ($got !== $want) {
        throw new LogicException('got ' . var_export($got, true) . ' instead of ' . var_export($want, true));
    }
}

/**
 * @template T of Throwable
 * @param class-string<T> $type
 * @return T
 */
function thrown(string $type, callable $call): Throwable
{
    try {
        $call();
    } catch (Throwable $e) {
        return $e instanceof $type ? $e : throw $e;
    }
    throw new LogicException('it was accepted');
}

function refused(int $status, string $code, callable $call): ApiError
{
    $e = thrown(ApiError::class, $call);
    equal([$e->status, $e->errorCode], [$status, $code]);
    return $e;
}

[$url, $token, $ca, $stub] = array_map(getenv(...), ['VF_URL', 'VF_TOKEN', 'VF_CA', 'VF_STUB']);

$fleet = new Client($url, $token, $ca);
equal($fleet->getSession()['role'], 'admin');
equal($fleet->getNode()['name'] !== '', true);
refused(401, 'unauthorized', fn () => (new Client($url, 'wrong', $ca))->getNode());
equal(str_contains(thrown(RuntimeException::class, fn () => (new Client($url, $token))->getNode())->getMessage(), 'certificate'), true);

$events = $fleet->streamEvents();
equal($fleet->createGroup(['name' => 'php', 'description' => 'Équipe'])['description'], 'Équipe');
foreach ($events as $event) {
    if (($event['group'] ?? '') === 'php') {
        break;
    }
}
equal($events->valid(), true);
unset($events);
refused(409, 'name_taken', fn () => $fleet->createGroup(['name' => 'php']));
equal(is_array($fleet->planChangeGroup('php', ['max_instances' => 3])['actions']), true);
equal($fleet->getGroup('php')['max_instances'] ?? 0, 0);
$fleet->createSecret('php', ['name' => 'key', 'value' => 'é&=/ ?']);
equal($fleet->readSecret('php', 'key')['value'], 'é&=/ ?');
$fleet->setScript('php', ['text' => "echo ok\n"]);
$fleet->planDeleteScript('php');
equal(in_array('php', array_column($fleet->listScripts()['items'], 'name'), true), true);
$fleet->deleteScript('php');
equal(strlen($fleet->downloadState()) > 1000, true);

$fake = new Client($stub, 'x');
equal($fake->wait(['id' => 'op1', 'status' => 'pending'])['error'], 'wait=30');
equal(thrown(OperationFailed::class, fn () => $fake->wait(['id' => 'op2', 'status' => 'pending']))->getMessage(), 'no space left');
$change = $fake->changeInstance('home/mqtt', ['memory' => null, 'vcpu' => 2]);
equal($change['error'], '{"memory":null,"vcpu":2}');
equal($change['instance'], '/api/v1/instances/home%2Fmqtt');
equal($change['future'], ['a' => 1]);
equal($fake->deleteApp('done'), null);
equal($fake->listAudit(action: ['a', 'b c'], limit: 5)['query'], 'action=a&action=b%20c&limit=5');
$problem = refused(400, 'invalid_request', fn () => $fake->deployApp('web'));
equal([$problem->getMessage(), $problem->details], ['body: ', ['field' => 'x']]);
refused(502, '', fn () => $fake->getNode());
refused(302, '', fn () => $fake->getSettings());
thrown(RuntimeException::class, fn () => (new Client($stub, 'x', timeout: 0.3))->getLoad());
thrown(InvalidArgumentException::class, fn () => $fake->getInstance(''));

equal(array_column(iterator_to_array($fake->followLogs('web', tail: 5), false), 'text'), ['démarré ✓', 'b']);
refused(404, 'not_found', fn () => $fake->followLogs('none'));
