# SDKs for the API of VirtualFleet

JavaScript, Python, Rust, Java and PHP. How to use them: [in English](../docs/en/sdk.md), [en français](../docs/fr/sdk.md).

Licence: [MIT](LICENSE), unlike the rest of the repository.

`internal/sdkgen` writes the methods and the types from `api/openapi.yaml`, with `make generate`. The requests, the errors and the streams are written by hand, in the `core` file of each language. `make sdk-check` tries them all against a real server, and `packaging/sdk` makes the packages of JavaScript, Python and Rust.
