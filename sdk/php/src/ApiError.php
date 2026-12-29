<?php

declare(strict_types=1);

namespace VirtualFleet;

/** The server refused a request. */
final class ApiError extends \RuntimeException
{
    /**
     * @param int $status the status of the HTTP answer
     * @param string $errorCode stable and made for programs, such as `not_found`; empty when the
     *                          answer does not come from VirtualFleet
     * @param array<string, string> $details
     */
    public function __construct(
        public readonly int $status,
        public readonly string $errorCode,
        string $message,
        public readonly array $details,
    ) {
        parent::__construct($message !== '' ? $message : "the server answered $status", $status);
    }
}
