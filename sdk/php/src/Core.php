<?php

declare(strict_types=1);

namespace VirtualFleet;

/**
 * @phpstan-import-type Operation from Client
 */
abstract class Core
{
    private readonly string $base;

    /**
     * @param string $url such as https://fleet.example.org:7443
     * @param string $token an API token
     * @param string|null $ca path of the certificate of the server, in PEM, when the system does
     *                        not know it
     * @param float $timeout how long to wait for the next byte, in seconds
     */
    public function __construct(
        string $url,
        #[\SensitiveParameter] private readonly string $token,
        private readonly ?string $ca = null,
        private readonly float $timeout = 90,
    ) {
        if (preg_match('~^https?://~', $url) !== 1) {
            throw new \InvalidArgumentException('the address must start with https://');
        }
        if ($ca !== null && !is_readable($ca)) {
            throw new \InvalidArgumentException("$ca cannot be read");
        }
        $this->base = rtrim($url, '/') . '/api/v1';
    }

    /**
     * Waits until an operation ends, and gives its final state.
     *
     * @param Operation $operation
     * @return Operation
     */
    public function wait(array $operation): array
    {
        while ($operation['status'] !== 'succeeded') {
            if ($operation['status'] === 'failed') {
                throw new OperationFailed($operation);
            }
            $operation = $this->getOperation($operation['id'], wait: 30);
        }
        return $operation;
    }

    /**
     * @return Operation
     */
    abstract public function getOperation(string $id, ?int $wait = null): array;

    protected static function segment(string|int $value): string
    {
        if ($value === '') {
            throw new \InvalidArgumentException('a name is missing');
        }
        return rawurlencode((string) $value);
    }

    /**
     * @param array<mixed>|null $body
     * @param array<string, mixed> $query
     */
    protected function json(string $verb, string $path, ?array $body = null, array $query = []): mixed
    {
        $text = $this->text($verb, $path, $body, $query);
        return $text === '' ? null : json_decode($text, true, flags: JSON_THROW_ON_ERROR);
    }

    /**
     * @param array<mixed>|null $body
     * @param array<string, mixed> $query
     */
    protected function text(string $verb, string $path, ?array $body = null, array $query = []): string
    {
        $answer = $this->send($verb, $path, $body, $query, 'application/json');
        try {
            return $this->read($answer);
        } finally {
            fclose($answer);
        }
    }

    /**
     * The request leaves now, not when the first item is read.
     *
     * @param array<mixed>|null $body
     * @param array<string, mixed> $query
     * @return \Generator<int, mixed, void, void>
     */
    protected function stream(string $verb, string $path, ?array $body = null, array $query = []): \Generator
    {
        return $this->events($this->send($verb, $path, $body, $query, 'text/event-stream'));
    }

    /**
     * @param resource $answer
     * @return \Generator<int, mixed, void, void>
     */
    private function events($answer): \Generator
    {
        $kind = '';
        $data = [];
        try {
            while (($line = fgets($answer)) !== false) {
                $line = rtrim($line, "\r\n");
                if ($line === '') {
                    if ($kind === 'end') {
                        return;
                    }
                    if ($data !== []) {
                        yield json_decode(implode("\n", $data), true, flags: JSON_THROW_ON_ERROR);
                    }
                    $kind = '';
                    $data = [];
                } elseif (str_starts_with($line, 'event:')) {
                    $kind = trim(substr($line, 6));
                } elseif (str_starts_with($line, 'data:')) {
                    $data[] = ltrim(substr($line, 5));
                }
            }
            $this->checkTime($answer);
        } finally {
            fclose($answer);
        }
    }

    /** @param resource $answer */
    private function read($answer): string
    {
        $text = stream_get_contents($answer);
        $this->checkTime($answer);
        return $text === false ? '' : $text;
    }

    /** @param resource $answer */
    private function checkTime($answer): void
    {
        if (stream_get_meta_data($answer)['timed_out']) {
            throw new \RuntimeException('the server does not answer');
        }
    }

    /**
     * @param array<mixed>|null $body
     * @param array<string, mixed> $query
     * @return resource
     */
    private function send(string $verb, string $path, ?array $body, array $query, string $accept)
    {
        $pairs = [];
        foreach ($query as $name => $value) {
            foreach (is_array($value) ? $value : [$value] as $item) {
                if ($item !== null) {
                    $pairs[] = $name . '=' . rawurlencode(is_bool($item) ? ($item ? 'true' : 'false') : (string) $item);
                }
            }
        }
        $headers = ["Accept: $accept", 'User-Agent: virtualfleet-sdk-php', 'Connection: close'];
        if ($this->token !== '') {
            $headers[] = "Authorization: Bearer {$this->token}";
        }
        // In HTTP/1.1, PHP waits for its buffer to be full before it gives a line of a stream.
        $http = ['method' => $verb, 'protocol_version' => $accept === 'text/event-stream' ? 1.0 : 1.1, 'ignore_errors' => true, 'follow_location' => 0, 'timeout' => $this->timeout];
        if ($body !== null) {
            $headers[] = 'Content-Type: application/json';
            // An empty array is an object here: every body is one.
            $http['content'] = json_encode($body === [] ? new \stdClass() : $body, JSON_THROW_ON_ERROR | JSON_PRESERVE_ZERO_FRACTION);
        } elseif ($verb !== 'GET') {
            $headers[] = 'Content-Length: 0';
        }
        $http['header'] = $headers;
        $ssl = $this->ca === null ? [] : ['cafile' => $this->ca];
        $url = $this->base . $path . ($pairs === [] ? '' : '?' . implode('&', $pairs));

        $problem = '';
        set_error_handler(static function (int $level, string $message) use (&$problem): bool {
            $problem .= ($problem === '' ? '' : ' ') . preg_replace('/^fopen\([^)]*\): /', '', $message);
            return true;
        });
        try {
            $answer = fopen($url, 'r', false, stream_context_create(['http' => $http, 'ssl' => $ssl]));
        } finally {
            restore_error_handler();
        }
        if ($answer === false) {
            throw new \RuntimeException("the server cannot be reached: $problem");
        }
        $lines = stream_get_meta_data($answer)['wrapper_data'] ?? [];
        $status = preg_match('~^HTTP/\S+ (\d{3})~', $lines[0] ?? '', $found) === 1 ? (int) $found[1] : 0;
        if ($status >= 200 && $status < 300) {
            return $answer;
        }
        try {
            // Without JSON, it is not from VirtualFleet: a relay in front of it, for example.
            $error = json_decode($this->read($answer), true);
        } finally {
            fclose($answer);
        }
        $error = is_array($error) ? $error : [];
        throw new ApiError($status, $error['code'] ?? '', $error['message'] ?? '', $error['details'] ?? []);
    }
}
