<?php

declare(strict_types=1);

namespace VirtualFleet;

/**
 * An operation ended on a failure.
 *
 * @phpstan-import-type Operation from Client
 */
final class OperationFailed extends \RuntimeException
{
    /** @param Operation $operation */
    public function __construct(public readonly array $operation)
    {
        parent::__construct($operation['error'] ?? "the operation {$operation['id']} failed");
    }
}
